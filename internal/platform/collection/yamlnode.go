package collection

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/wblech/lazyreq/internal/platform/jsonvalue"
)

// nodeToValue converts a YAML node into a jsonvalue.Value. Numbers keep their
// literal text; YAML-only numbers (0x1F, .inf) that are not valid JSON become
// strings so the tree can always be marshalled as JSON.
func nodeToValue(n *yaml.Node) (jsonvalue.Value, error) {
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return jsonvalue.Null(), nil
		}
		return nodeToValue(n.Content[0])
	case yaml.AliasNode:
		return nodeToValue(n.Alias)
	case yaml.SequenceNode:
		return sequenceToValue(n)
	case yaml.MappingNode:
		return mappingToValue(n)
	}
	return scalarToValue(n), nil
}

func sequenceToValue(n *yaml.Node) (jsonvalue.Value, error) {
	items := make([]jsonvalue.Value, 0, len(n.Content))
	for _, c := range n.Content {
		v, err := nodeToValue(c)
		if err != nil {
			return jsonvalue.Null(), err
		}
		items = append(items, v)
	}
	return jsonvalue.Array(items...), nil
}

func mappingToValue(n *yaml.Node) (jsonvalue.Value, error) {
	members := make([]jsonvalue.Member, 0, len(n.Content)/2)
	for i := 0; i+1 < len(n.Content); i += 2 {
		v, err := nodeToValue(n.Content[i+1])
		if err != nil {
			return jsonvalue.Null(), err
		}
		members = append(members, jsonvalue.Member{Key: n.Content[i].Value, Value: v})
	}
	return jsonvalue.Object(members...), nil
}

func scalarToValue(n *yaml.Node) jsonvalue.Value {
	switch n.ShortTag() {
	case "!!null":
		return jsonvalue.Null()
	case "!!bool":
		return jsonvalue.Value{Kind: jsonvalue.KindBool, Bool: strings.EqualFold(n.Value, "true")}
	case "!!int", "!!float":
		return numberOrString(n.Value)
	}
	return jsonvalue.String(n.Value)
}

func numberOrString(lit string) jsonvalue.Value {
	parsed, err := jsonvalue.Parse([]byte(lit))
	if err != nil || parsed.Kind != jsonvalue.KindNumber {
		return jsonvalue.String(lit)
	}
	return parsed
}

// numberTag is !!int for plain integer literals and !!float when the text
// has a fraction or exponent, so integers are not written as floats.
func numberTag(lit string) string {
	if strings.ContainsAny(lit, ".eE") {
		return "!!float"
	}
	return "!!int"
}

// valueToNode is the inverse of nodeToValue, used when writing requests.
func valueToNode(v jsonvalue.Value) *yaml.Node {
	switch v.Kind {
	case jsonvalue.KindBool:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: fmt.Sprintf("%t", v.Bool)}
	case jsonvalue.KindNumber:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: numberTag(string(v.Number)), Value: string(v.Number)}
	case jsonvalue.KindString:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v.Str}
	case jsonvalue.KindArray:
		return sequenceNode(v)
	case jsonvalue.KindObject:
		return mappingNode(v)
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
}

func sequenceNode(v jsonvalue.Value) *yaml.Node {
	node := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	for _, it := range v.Items {
		node.Content = append(node.Content, valueToNode(it))
	}
	return node
}

func mappingNode(v jsonvalue.Value) *yaml.Node {
	node := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	for _, m := range v.Members {
		key := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: m.Key}
		node.Content = append(node.Content, key, valueToNode(m.Value))
	}
	return node
}

type bodyIn struct {
	JSON yaml.Node         `yaml:"json"`
	Text *string           `yaml:"text"`
	Form map[string]string `yaml:"form"`
}

type bodyOut struct {
	JSON *yaml.Node        `yaml:"json,omitempty"`
	Text *string           `yaml:"text,omitempty"`
	Form map[string]string `yaml:"form,omitempty"`
}

// UnmarshalYAML reads `json:`, `text:` or `form:` and converts the JSON part
// into a jsonvalue.Value.
func (b *Body) UnmarshalYAML(n *yaml.Node) error {
	var in bodyIn
	if err := n.Decode(&in); err != nil {
		return err
	}
	*b = Body{Text: in.Text, Form: in.Form}
	if in.JSON.Kind == 0 {
		return nil
	}
	v, err := nodeToValue(&in.JSON)
	if err != nil {
		return err
	}
	b.JSON = &v
	return nil
}

// any is forced by the yaml.Marshaler interface.
// MarshalYAML writes the body with `json:` as a native YAML tree.
func (b Body) MarshalYAML() (any, error) {
	out := bodyOut{Text: b.Text, Form: b.Form}
	if b.JSON != nil {
		out.JSON = valueToNode(*b.JSON)
	}
	return out, nil
}

type exampleIn struct {
	Name   string    `yaml:"name"`
	Status int       `yaml:"status"`
	Body   yaml.Node `yaml:"body"`
}

type exampleOut struct {
	Name   string     `yaml:"name,omitempty"`
	Status int        `yaml:"status,omitempty"`
	Body   *yaml.Node `yaml:"body,omitempty"`
}

// UnmarshalYAML reads an example and converts its body to a jsonvalue.Value.
func (e *Example) UnmarshalYAML(n *yaml.Node) error {
	var in exampleIn
	if err := n.Decode(&in); err != nil {
		return err
	}
	*e = Example{Name: in.Name, Status: in.Status, Body: jsonvalue.Null()}
	if in.Body.Kind == 0 {
		return nil
	}
	v, err := nodeToValue(&in.Body)
	e.Body = v
	return err
}

// any is forced by the yaml.Marshaler interface.
// MarshalYAML writes the example, omitting a null body.
func (e Example) MarshalYAML() (any, error) {
	out := exampleOut{Name: e.Name, Status: e.Status}
	if e.Body.Kind != jsonvalue.KindNull {
		out.Body = valueToNode(e.Body)
	}
	return out, nil
}

type plainVarDecl VarDecl

// UnmarshalYAML accepts the short form `tenant: acme` besides the full map.
func (d *VarDecl) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode {
		var plain plainVarDecl
		err := n.Decode(&plain)
		*d = VarDecl(plain)
		return err
	}
	*d = VarDecl{}
	if n.ShortTag() == "!!null" {
		return nil
	}
	s := n.Value
	d.Value = &s
	return nil
}

// UnmarshalYAML accepts `confirm`, `readonly` and the boolean `false`.
func (p *Protection) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode {
		return fmt.Errorf("protected inválido: valor não escalar na linha %d (esperado: false, confirm ou readonly)", n.Line)
	}
	switch strings.ToLower(n.Value) {
	case "false", "":
		*p = ProtectNone
	case string(ProtectConfirm):
		*p = ProtectConfirm
	case string(ProtectReadonly):
		*p = ProtectReadonly
	default:
		return fmt.Errorf("protected inválido: %q (esperado: false, confirm ou readonly)", n.Value)
	}
	return nil
}
