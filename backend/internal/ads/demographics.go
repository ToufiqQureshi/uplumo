package ads

import (
	"errors"
	"slices"
)

// Demographics narrows who sees a Search campaign. A campaign reaches every
// age, gender, income and parental status unless a value is excluded, so a
// choice here becomes an exclusion of every value the customer did not pick
// (and of "undetermined", the people Google cannot place). An empty list, or
// every value, means no restriction. Values are Google Ads API v26 enum names.
type Demographics struct {
	AgeRanges []string `json:"ageRanges,omitempty"`
	Genders   []string `json:"genders,omitempty"`
	Incomes   []string `json:"incomes,omitempty"`
	Parental  []string `json:"parental,omitempty"`
}

// dimension is one demographic criterion kind on an ad group.
type dimension struct {
	field string
	// values are the specific values a customer can pick; undetermined is
	// the one Google adds for people it cannot place.
	values       []string
	undetermined string
}

var (
	ageDimension = dimension{"ageRange",
		[]string{"AGE_RANGE_18_24", "AGE_RANGE_25_34", "AGE_RANGE_35_44", "AGE_RANGE_45_54", "AGE_RANGE_55_64", "AGE_RANGE_65_UP"}, "AGE_RANGE_UNDETERMINED"}
	genderDimension = dimension{"gender", []string{"FEMALE", "MALE"}, "UNDETERMINED"}
	incomeDimension = dimension{"incomeRange",
		[]string{"INCOME_RANGE_0_50", "INCOME_RANGE_50_60", "INCOME_RANGE_60_70", "INCOME_RANGE_70_80", "INCOME_RANGE_80_90", "INCOME_RANGE_90_UP"}, "INCOME_RANGE_UNDETERMINED"}
	parentalDimension = dimension{"parentalStatus", []string{"NOT_A_PARENT", "PARENT"}, "UNDETERMINED"}
)

func (d Demographics) picks() []struct {
	dimension
	chosen []string
} {
	return []struct {
		dimension
		chosen []string
	}{{ageDimension, d.AgeRanges}, {genderDimension, d.Genders}, {incomeDimension, d.Incomes}, {parentalDimension, d.Parental}}
}

func (d Demographics) validate() error {
	for _, pick := range d.picks() {
		seen := map[string]bool{}
		for _, value := range pick.chosen {
			if !slices.Contains(pick.values, value) || seen[value] {
				return errors.New("choose each demographic value once, from the lists offered")
			}
			seen[value] = true
		}
	}
	return nil
}

// restricted reports whether the customer picked some, but not all, values.
func (p dimension) restricted(chosen []string) bool {
	return len(chosen) > 0 && len(chosen) < len(p.values)
}

// exclusions are the negative ad group criteria that keep the ads from
// everyone the customer did not choose. Each one is one mutate operation.
func (d Demographics) exclusions(group string) []operation {
	var out []operation
	for _, pick := range d.picks() {
		if !pick.restricted(pick.chosen) {
			continue
		}
		for _, value := range append(slices.Clone(pick.values), pick.undetermined) {
			if slices.Contains(pick.chosen, value) {
				continue
			}
			out = append(out, create("adGroupCriterion", operation{"adGroup": group, "negative": true, pick.field: operation{"type": value}}))
		}
	}
	return out
}
