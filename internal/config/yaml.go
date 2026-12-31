package config

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/galleto/CraftEnCasa/internal/idioma"
)

// YAMLValue es un valor y su sitio, como "bedrock.port".
type YAMLValue struct {
	Path  string
	Value any
}

// UpdateYAML cambia solo esos valores y conserva el resto con sus comentarios. Si el
// archivo no existe, lo crea.
func UpdateYAML(path string, values ...YAMLValue) error {
	old, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	bad := errors.New(idioma.T("el archivo ") + filepath.Base(path) + idioma.T(" de ") + filepath.Base(filepath.Dir(path)) + idioma.T(" está dañado; bórralo para crearlo de nuevo"))
	var doc yaml.Node
	if yaml.Unmarshal(old, &doc) != nil {
		return bad
	}
	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode}}}
	}
	for _, v := range values {
		n := doc.Content[0]
		for _, key := range strings.Split(v.Path, ".") {
			if n = child(n, key); n == nil {
				return bad
			}
		}
		var fresh yaml.Node
		if err := fresh.Encode(v.Value); err != nil {
			return err
		}
		fresh.HeadComment, fresh.LineComment, fresh.FootComment = n.HeadComment, n.LineComment, n.FootComment
		*n = fresh
	}
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return err
	}
	if bytes.Equal(out.Bytes(), old) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return WriteAtomic(path, out.Bytes())
}

// child devuelve el valor de key, creandolo si falta; nil si n no es una lista de claves.
func child(n *yaml.Node, key string) *yaml.Node {
	if n.Kind == 0 || n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		*n = yaml.Node{Kind: yaml.MappingNode}
	}
	if n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	v := &yaml.Node{}
	n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, v)
	return v
}
