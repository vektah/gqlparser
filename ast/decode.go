package ast

import (
	"encoding/json"
)

// UnmarshalSelectionSet decodes a JSON array of selections, as json.Marshal
// writes a SelectionSet. JSON null decodes to a nil SelectionSet.
//
// The JSON of a selection does not name its kind, so the keys decide it:
// only an inline fragment has "TypeCondition", and of the other two only a
// field has "Alias", "Arguments" or "SelectionSet". An object with none of
// these keys is a fragment spread.
func UnmarshalSelectionSet(b []byte) (SelectionSet, error) {
	var tmp []json.RawMessage

	if err := json.Unmarshal(b, &tmp); err != nil {
		return nil, err
	}
	if tmp == nil {
		return nil, nil
	}

	result := make([]Selection, 0, len(tmp))
	for _, item := range tmp {
		var keys map[string]json.RawMessage
		if err := json.Unmarshal(item, &keys); err != nil {
			return nil, err
		}

		var selection Selection
		switch {
		case hasKey(keys, "TypeCondition"):
			selection = &InlineFragment{}
		case hasKey(keys, "Alias"), hasKey(keys, "Arguments"), hasKey(keys, "SelectionSet"):
			selection = &Field{}
		default:
			selection = &FragmentSpread{}
		}
		if err := json.Unmarshal(item, selection); err != nil {
			return nil, err
		}
		result = append(result, selection)
	}

	return result, nil
}

func hasKey(keys map[string]json.RawMessage, key string) bool {
	_, ok := keys[key]
	return ok
}

func (f *FragmentDefinition) UnmarshalJSON(b []byte) error {
	var tmp map[string]json.RawMessage
	if err := json.Unmarshal(b, &tmp); err != nil {
		return err
	}
	for k := range tmp {
		switch k {
		case "Description":
			err := json.Unmarshal(tmp[k], &f.Description)
			if err != nil {
				return err
			}
		case "Comment":
			err := json.Unmarshal(tmp[k], &f.Comment)
			if err != nil {
				return err
			}
		case "Name":
			err := json.Unmarshal(tmp[k], &f.Name)
			if err != nil {
				return err
			}
		case "VariableDefinition":
			err := json.Unmarshal(tmp[k], &f.VariableDefinition)
			if err != nil {
				return err
			}
		case "TypeCondition":
			err := json.Unmarshal(tmp[k], &f.TypeCondition)
			if err != nil {
				return err
			}
		case "Directives":
			err := json.Unmarshal(tmp[k], &f.Directives)
			if err != nil {
				return err
			}
		case "SelectionSet":
			ss, err := UnmarshalSelectionSet(tmp[k])
			if err != nil {
				return err
			}
			f.SelectionSet = ss
		case "Definition":
			err := json.Unmarshal(tmp[k], &f.Definition)
			if err != nil {
				return err
			}
		case "Position":
			err := json.Unmarshal(tmp[k], &f.Position)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (f *InlineFragment) UnmarshalJSON(b []byte) error {
	var tmp map[string]json.RawMessage
	if err := json.Unmarshal(b, &tmp); err != nil {
		return err
	}
	for k := range tmp {
		switch k {
		case "Comment":
			err := json.Unmarshal(tmp[k], &f.Comment)
			if err != nil {
				return err
			}
		case "TypeCondition":
			err := json.Unmarshal(tmp[k], &f.TypeCondition)
			if err != nil {
				return err
			}
		case "Directives":
			err := json.Unmarshal(tmp[k], &f.Directives)
			if err != nil {
				return err
			}
		case "SelectionSet":
			ss, err := UnmarshalSelectionSet(tmp[k])
			if err != nil {
				return err
			}
			f.SelectionSet = ss
		case "ObjectDefinition":
			err := json.Unmarshal(tmp[k], &f.ObjectDefinition)
			if err != nil {
				return err
			}
		case "Position":
			err := json.Unmarshal(tmp[k], &f.Position)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (f *OperationDefinition) UnmarshalJSON(b []byte) error {
	var tmp map[string]json.RawMessage
	if err := json.Unmarshal(b, &tmp); err != nil {
		return err
	}
	for k := range tmp {
		switch k {
		case "Description":
			err := json.Unmarshal(tmp[k], &f.Description)
			if err != nil {
				return err
			}
		case "Comment":
			err := json.Unmarshal(tmp[k], &f.Comment)
			if err != nil {
				return err
			}
		case "Operation":
			err := json.Unmarshal(tmp[k], &f.Operation)
			if err != nil {
				return err
			}
		case "Name":
			err := json.Unmarshal(tmp[k], &f.Name)
			if err != nil {
				return err
			}
		case "VariableDefinitions":
			err := json.Unmarshal(tmp[k], &f.VariableDefinitions)
			if err != nil {
				return err
			}
		case "Directives":
			err := json.Unmarshal(tmp[k], &f.Directives)
			if err != nil {
				return err
			}
		case "SelectionSet":
			ss, err := UnmarshalSelectionSet(tmp[k])
			if err != nil {
				return err
			}
			f.SelectionSet = ss
		case "Position":
			err := json.Unmarshal(tmp[k], &f.Position)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func (f *Field) UnmarshalJSON(b []byte) error {
	var tmp map[string]json.RawMessage
	if err := json.Unmarshal(b, &tmp); err != nil {
		return err
	}
	for k := range tmp {
		switch k {
		case "Comment":
			err := json.Unmarshal(tmp[k], &f.Comment)
			if err != nil {
				return err
			}
		case "Alias":
			err := json.Unmarshal(tmp[k], &f.Alias)
			if err != nil {
				return err
			}
		case "Name":
			err := json.Unmarshal(tmp[k], &f.Name)
			if err != nil {
				return err
			}
		case "Arguments":
			err := json.Unmarshal(tmp[k], &f.Arguments)
			if err != nil {
				return err
			}
		case "Directives":
			err := json.Unmarshal(tmp[k], &f.Directives)
			if err != nil {
				return err
			}
		case "SelectionSet":
			ss, err := UnmarshalSelectionSet(tmp[k])
			if err != nil {
				return err
			}
			f.SelectionSet = ss
		case "Position":
			err := json.Unmarshal(tmp[k], &f.Position)
			if err != nil {
				return err
			}
		case "Definition":
			err := json.Unmarshal(tmp[k], &f.Definition)
			if err != nil {
				return err
			}
		case "ObjectDefinition":
			err := json.Unmarshal(tmp[k], &f.ObjectDefinition)
			if err != nil {
				return err
			}
		}
	}
	return nil
}
