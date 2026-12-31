package cmccloudv2

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/terraform"
)

// fakeIamAPI is a fake of the /iam/user API.
type fakeIamAPI struct {
	sync.Mutex
	users   map[string]fakeObject
	creates int
	hidden  bool // new users are not found yet
	status  int  // when set, reading or deleting a user fails with this status
}

func (f *fakeIamAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.Lock()
	defer f.Unlock()
	reply := func(status int, body interface{}) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}
	fail := func(status int, message string) {
		reply(status, fakeObject{"success": false, "error": fakeObject{"code": status, "message": message}})
	}
	name := strings.TrimPrefix(r.URL.Path, "/iam/user/")
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/iam/user":
		var body fakeObject
		_ = json.NewDecoder(r.Body).Decode(&body)
		username := fmt.Sprintf("domain_%v", body["username"])
		user := fakeObject{"id": "1", "username": username, "short_name": body["username"],
			"firstName": body["first_name"], "lastName": body["last_name"], "email": body["email"], "enabled": true}
		f.creates++
		if !f.hidden {
			f.users[username] = user
		}
		reply(http.StatusOK, user)
	case f.status != 0:
		fail(f.status, "try again later")
	case f.users[name] == nil:
		fail(http.StatusNotFound, "user not found")
	case r.Method == http.MethodDelete:
		delete(f.users, name)
		reply(http.StatusOK, fakeObject{"success": true})
	default:
		reply(http.StatusOK, f.users[name])
	}
}

func newFakeIamAPI(t *testing.T) (*fakeIamAPI, string) {
	f := &fakeIamAPI{users: map[string]fakeObject{}}
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	return f, server.URL
}

func iamUserConfig(url string) string {
	return fmt.Sprintf(`
provider "cmccloudv2" {
  api_endpoint = %q
  api_key      = "k"
  project_id   = "p"
  region_id    = "r"
}

resource "cmccloudv2_iam_user" "user" {
  short_name = "dev"
  first_name = "Test"
  last_name  = "User"
  password   = "Fake-password-1!"
  enabled    = true
}
`, url)
}

func iamUserTest(t *testing.T, steps ...resource.TestStep) {
	resource.UnitTest(t, resource.TestCase{
		Providers: map[string]terraform.ResourceProvider{"cmccloudv2": Provider()},
		Steps:     steps,
	})
}

func (f *fakeIamAPI) remove(username string) {
	f.Lock()
	defer f.Unlock()
	delete(f.users, username)
}

// A user deleted outside Terraform is planned for creation again.
func TestIamUserDeletedOutsideTerraform(t *testing.T) {
	f, url := newFakeIamAPI(t)
	config := iamUserConfig(url)
	iamUserTest(t,
		resource.TestStep{Config: config, Check: resource.TestCheckResourceAttr("cmccloudv2_iam_user.user", "username", "domain_dev")},
		resource.TestStep{PreConfig: func() { f.remove("domain_dev") }, Config: config,
			Check: resource.TestCheckResourceAttr("cmccloudv2_iam_user.user", "username", "domain_dev")},
	)
	if f.creates != 2 {
		t.Fatalf("expected the user to be created again, got %d creates", f.creates)
	}
}

// Any other error must not drop the user from the state.
func TestIamUserReadError(t *testing.T) {
	f, url := newFakeIamAPI(t)
	provider := Provider().(*schema.Provider)
	err := provider.Configure(terraform.NewResourceConfigRaw(map[string]interface{}{
		"api_endpoint": url, "api_key": "k", "project_id": "p", "region_id": "r",
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusInternalServerError} {
		f.status = status
		d := resourceIamUser().TestResourceData()
		d.SetId("domain_dev")
		if err := resourceIamUserRead(d, provider.Meta()); err == nil {
			t.Fatalf("status %d: expected an error", status)
		}
		if d.Id() != "domain_dev" {
			t.Fatalf("status %d: the user was dropped from the state", status)
		}
	}
}

// Importing a user that does not exist is a clear error.
func TestIamUserImportNotFound(t *testing.T) {
	_, url := newFakeIamAPI(t)
	config := iamUserConfig(url)
	iamUserTest(t,
		resource.TestStep{Config: config},
		resource.TestStep{Config: config, ResourceName: "cmccloudv2_iam_user.user", ImportState: true, ImportStateId: "domain_typo",
			ExpectError: regexp.MustCompile("iam user domain_typo not found")},
	)
}

// A user that cannot be read right after its creation is an error, not a missing user.
func TestIamUserNotFoundAfterCreate(t *testing.T) {
	f, url := newFakeIamAPI(t)
	config := iamUserConfig(url)
	f.hidden = true
	iamUserTest(t, resource.TestStep{Config: config, ExpectError: regexp.MustCompile("error retrieving iam user")})
}
