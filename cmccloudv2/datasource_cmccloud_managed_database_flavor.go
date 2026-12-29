package cmccloudv2

import (
	"fmt"
	"strings"

	"github.com/cmc-cloud/terraform-provider-cmccloudv2/gocmcapiv2"
	"github.com/hashicorp/terraform-plugin-sdk/helper/schema"
)

func datasourceManagedDatabaseFlavor(engine managedDatabaseEngine) *schema.Resource {
	return &schema.Resource{
		Description: fmt.Sprintf("Gets a flavor for `%s_instance`", engine.prefix),
		Read:        engine.crud(datasourceManagedDatabaseFlavorRead),
		Schema: map[string]*schema.Schema{
			"flavor_id": {
				Type:        schema.TypeString,
				Optional:    true,
				Description: "Filter by id of the flavor",
			},
			"name": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "Filter by name of the flavor (case-insensitive), match exactly",
			},
			"cpu": {
				Type:        schema.TypeInt,
				Optional:    true,
				Computed:    true,
				Description: "Filter by number of vcpus of the flavor",
			},
			"ram": {
				Type:        schema.TypeInt,
				Optional:    true,
				Computed:    true,
				Description: "Filter by ram size (GB) of the flavor",
			},
		},
	}
}

func datasourceManagedDatabaseFlavorRead(engine managedDatabaseEngine, d *schema.ResourceData, meta interface{}) error {
	flavors, err := engine.service(meta).ListFlavors()
	if err != nil {
		return fmt.Errorf("error when get %s flavors: %v", engine.label, err)
	}
	var matched []gocmcapiv2.ManagedDatabaseFlavor
	for _, flavor := range flavors {
		if v := d.Get("flavor_id").(string); v != "" && v != flavor.ID {
			continue
		}
		if v := d.Get("name").(string); v != "" && !strings.EqualFold(v, flavor.Name) {
			continue
		}
		if v := d.Get("cpu").(int); v != 0 && v != int(flavor.Vcpus) {
			continue
		}
		if v := d.Get("ram").(int); v != 0 && v != int(flavor.RAM) {
			continue
		}
		matched = append(matched, flavor)
	}
	if err := checkManagedDatabaseSingleResult(len(matched)); err != nil {
		return err
	}
	d.SetId(matched[0].ID)
	_ = d.Set("flavor_id", matched[0].ID)
	_ = d.Set("name", matched[0].Name)
	_ = d.Set("cpu", int(matched[0].Vcpus))
	_ = d.Set("ram", int(matched[0].RAM))
	return nil
}

func checkManagedDatabaseSingleResult(count int) error {
	if count < 1 {
		return fmt.Errorf("your query returned no results. Please change your search criteria and try again")
	}
	if count > 1 {
		return fmt.Errorf("your query returned more than one result. Please try a more specific search criteria")
	}
	return nil
}
