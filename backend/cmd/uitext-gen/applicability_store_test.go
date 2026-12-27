package main

import (
	"testing"

	"google.golang.org/protobuf/types/descriptorpb"
)

func TestStoreCategoriesMustEqualTheStoreAssessableOnes(t *testing.T) {
	for name, c := range map[string]struct {
		foodSafety, spam []string
		ok               bool
	}{
		"相等": {[]string{"CONTENT_KIND_PRODUCT", "CONTENT_KIND_STORE"}, []string{"CONTENT_KIND_POST"}, true},
		"STORE 多了不能認定店家的類別": {[]string{"CONTENT_KIND_PRODUCT", "CONTENT_KIND_STORE"}, []string{"CONTENT_KIND_POST", "CONTENT_KIND_STORE"}, false},
		"STORE 少了可以認定店家的類別": {[]string{"CONTENT_KIND_PRODUCT"}, []string{"CONTENT_KIND_POST", "CONTENT_KIND_STORE"}, false},
	} {
		image := acceptedImage([]int32{1}, true)
		for _, file := range image.File {
			switch file.GetName() {
			case "hawkr/seller/v1alpha1/content_kind.proto":
				file.EnumType = []*descriptorpb.EnumDescriptorProto{enumProto("ContentKind", "CONTENT_KIND_", "POST", "PRODUCT", "STORE")}
			case "hawkr/common/v1alpha1/policy_category.proto":
				file.EnumType[0].Value[1].Options = applicabilityOptions(c.foodSafety, true)
				file.EnumType[0].Value[2].Options = applicabilityOptions(c.spam, false)
			}
		}
		schema, err := LoadSchema(image)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := schema.policyApplicability(); (err == nil) != c.ok {
			t.Errorf("%s：err = %v", name, err)
		}
	}
}
