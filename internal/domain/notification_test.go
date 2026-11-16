package domain

import (
	"fmt"
	"testing"
)

func TestEvent_Audience(t *testing.T) {
	tests := []struct {
		gender  EventGender
		cat     Category
		genders string
		cats    string
	}{
		{EventMasculino, CategoryC, "[masculino]", "[B C D]"},
		{EventFeminino, CategoryA, "[feminino]", "[A B]"},
		{EventMisto, CategoryE, "[masculino feminino]", "[D E]"},
		{EventLivre, CategoryB, "[masculino feminino]", "[A B C]"},
	}
	for _, tt := range tests {
		e := Event{CreatorID: "c1", Gender: tt.gender, Category: tt.cat}
		a := e.Audience()
		if fmt.Sprint(a.Genders) != tt.genders || fmt.Sprint(a.Categories) != tt.cats || a.ExcludeUserID != "c1" {
			t.Errorf("%s/%s: %+v", tt.gender, tt.cat, a)
		}
	}
}
