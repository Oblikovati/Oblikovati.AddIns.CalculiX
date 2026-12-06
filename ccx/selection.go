// SPDX-License-Identifier: GPL-2.0-only

package ccx

import (
	"encoding/base64"
	"strings"
)

// faceRefPrefix is how the host's selection encodes a face: "face/" + URL-safe base64 of
// the raw reference key (model/feature/work_surface_ref.go). face.calculateFacets, by
// contrast, resolves the RAW key bytes — so a selection reference must be decoded before
// it is used to address a face.
const (
	faceRefPrefix   = "face/"
	edgeRefPrefix   = "edge/"
	vertexRefPrefix = "vertex/"
)

// SelectedEntityKind identifies the topology level of a decoded selection reference (#71).
type SelectedEntityKind string

const (
	EntityFace   SelectedEntityKind = "face"
	EntityEdge   SelectedEntityKind = "edge"
	EntityVertex SelectedEntityKind = "vertex"
)

// SelectedEntity is a decoded host selection reference carrying its topology kind and raw key (#71).
type SelectedEntity struct {
	Kind SelectedEntityKind
	Key  string
}

// decodeSelectedEntities decodes face, edge, and vertex selection references into raw keys (#71).
func decodeSelectedEntities(refs []string) []SelectedEntity {
	out := make([]SelectedEntity, 0, len(refs))
	for _, ref := range refs {
		if ent, ok := decodeEntityRef(ref); ok {
			out = append(out, ent)
		}
	}
	return out
}

func decodeEntityRef(ref string) (SelectedEntity, bool) {
	for _, p := range []struct {
		prefix string
		kind   SelectedEntityKind
	}{
		{faceRefPrefix, EntityFace},
		{edgeRefPrefix, EntityEdge},
		{vertexRefPrefix, EntityVertex},
	} {
		if strings.HasPrefix(ref, p.prefix) {
			raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(ref, p.prefix))
			if err != nil {
				return SelectedEntity{}, false
			}
			return SelectedEntity{Kind: p.kind, Key: string(raw)}, true
		}
	}
	return SelectedEntity{}, false
}

// decodeSelectedFaces keeps only the face references in a selection and decodes each into
// the raw reference key face.calculateFacets resolves. Non-face references (edges,
// vertices, work geometry, …) are dropped.
func decodeSelectedFaces(refs []string) []string {
	out := make([]string, 0, len(refs))
	for _, ref := range refs {
		if key, ok := decodeFaceRef(ref); ok {
			out = append(out, key)
		}
	}
	return out
}

// decodeFaceRef turns a "face/<url-base64>" selection reference into its raw key, or
// reports false for a non-face / malformed reference.
func decodeFaceRef(ref string) (string, bool) {
	if !strings.HasPrefix(ref, faceRefPrefix) {
		return "", false
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(ref, faceRefPrefix))
	if err != nil {
		return "", false
	}
	return string(raw), true
}
