package portfolio

import (
	"fmt"
	"testing"

	"buf.build/go/protovalidate"
	"github.com/Aditya-0011/common/contracts/go/manager"
	"google.golang.org/protobuf/proto"
)

func TestTechnologyRequestValidation(t *testing.T) {
	validator, err := protovalidate.New()
	if err != nil {
		t.Fatal(err)
	}

	create := func(category manager.TechnologyCategory, visibility manager.TechnologyVisibility) proto.Message {
		return &manager.TechnologyCreateRequest{
			UserId:           1,
			Name:             "Go",
			ImageUrl:         "https://example.com/go.svg",
			FallbackImageUrl: "https://example.com/go.png",
			Category:         category,
			Visibility:       visibility,
		}
	}
	update := func(category manager.TechnologyCategory, visibility manager.TechnologyVisibility) proto.Message {
		return &manager.TechnologyUpdateRequest{
			UserId:           1,
			Id:               7,
			Name:             "Go",
			ImageUrl:         "https://example.com/go.svg",
			FallbackImageUrl: "https://example.com/go.png",
			Category:         category,
			Visibility:       visibility,
		}
	}

	allowed := map[int32]bool{1: true, 2: true, 3: true, 4: true, 5: true, 8: true, 9: true, 10: true}
	for category := int32(0); category <= 11; category++ {
		for visibility := int32(0); visibility <= 4; visibility++ {
			want := allowed[category] && visibility >= 1 && visibility <= 3
			for kind, build := range map[string]func(manager.TechnologyCategory, manager.TechnologyVisibility) proto.Message{"create": create, "update": update} {
				t.Run(fmt.Sprintf("%s category %d visibility %d", kind, category, visibility), func(t *testing.T) {
					err := validator.Validate(build(manager.TechnologyCategory(category), manager.TechnologyVisibility(visibility)))
					if (err == nil) != want {
						t.Fatalf("valid %v, got error %v", want, err)
					}
				})
			}
		}
	}
}
