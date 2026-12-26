package exporter

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"image"
	"io"
	"path"
	"strconv"
	"strings"
)

// VerifyPowerPoint audits the newly written package before it can replace a
// user's file. This is a structural check, not a guarantee of Office layout.
func VerifyPowerPoint(ctx context.Context, r io.ReaderAt, size int64, expected int) error {
	z, e := zip.NewReader(r, size)
	if e != nil || expected < 1 {
		return fail("PPTX_INVALID_PACKAGE", "pptx")
	}
	bad := func(name string) error { return fail("PPTX_INVALID_PART", "pptx", name) }
	parts := map[string]*zip.File{}
	for _, f := range z.File {
		if f.UncompressedSize64 == 0 || parts[f.Name] != nil || path.Clean(f.Name) != f.Name || strings.ContainsAny(f.Name, ":\\") || strings.HasPrefix(f.Name, "/") {
			return bad(f.Name)
		}
		parts[f.Name] = f
	}
	for _, name := range []string{"[Content_Types].xml", "_rels/.rels", "ppt/presentation.xml", "ppt/_rels/presentation.xml.rels", "ppt/slideMasters/slideMaster1.xml", "ppt/slideLayouts/slideLayout1.xml", "ppt/theme/theme1.xml"} {
		if parts[name] == nil {
			return bad(name)
		}
	}
	rels := map[string]map[string]string{}
	refs := map[string][]string{}
	overrides, types := map[string]bool{}, map[string]bool{}
	order := []string{}
	slides := 0
	reachable := map[string]bool{}
	for _, f := range z.File {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		name := f.Name
		input, e := f.Open()
		if e != nil {
			return bad(name)
		}
		ext := strings.TrimPrefix(path.Ext(name), ".")
		if ext != "rels" && ext != "xml" {
			if !strings.HasPrefix(name, "ppt/media/") {
				input.Close()
				return bad(name)
			}
			var prefix [16]byte
			n, err := io.ReadFull(input, prefix[:])
			if err != nil {
				input.Close()
				return bad(name)
			}
			reader := io.MultiReader(bytes.NewReader(prefix[:n]), input)
			switch ext {
			case "png", "jpg":
				config, format, err := image.DecodeConfig(reader)
				if err != nil || config.Width < 1 || config.Height < 1 || !(format == "png" && ext == "png" || format == "jpeg" && ext == "jpg") {
					input.Close()
					return bad(name)
				}
			case "mp4":
				if string(prefix[4:8]) != "ftyp" {
					input.Close()
					return bad(name)
				}
			case "svg":
				if !strings.Contains(string(prefix[:]), "<svg") {
					input.Close()
					return bad(name)
				}
			default:
				input.Close()
				return bad(name)
			}
			_, err = io.Copy(io.Discard, input)
			input.Close()
			if err != nil {
				return bad(name)
			}
			continue
		}
		isSlide := path.Dir(name) == "ppt/slides" && ext == "xml"
		if isSlide {
			slides++
		}
		host := ""
		if ext == "rels" {
			if name != "_rels/.rels" {
				host = path.Join(path.Dir(path.Dir(name)), strings.TrimSuffix(path.Base(name), ".rels"))
				if parts[host] == nil {
					input.Close()
					return bad(name)
				}
			}
			rels[host] = map[string]string{}
		}
		ids, names := map[string]bool{}, map[string]bool{}
		connectors := []string{}
		timeIDs, topLevel := map[string]bool{}, map[string]bool{}
		treeDepth := 0
		var timeRefs []string
		slideIDs := map[string]bool{}
		decoder := xml.NewDecoder(input)
		depth, roots := 0, 0
		for {
			token, err := decoder.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				input.Close()
				return bad(name)
			}
			if _, ok := token.(xml.EndElement); ok {
				depth--
				continue
			}
			v, ok := token.(xml.StartElement)
			if !ok {
				continue
			}
			if depth == 0 {
				roots++
			}
			depth++
			attrs := map[string]string{}
			for _, a := range v.Attr {
				if a.Name.Space == "http://schemas.openxmlformats.org/officeDocument/2006/relationships" {
					if a.Value != "" {
						refs[name] = append(refs[name], a.Value)
					}
					attrs["r:"+a.Name.Local] = a.Value
				} else {
					attrs[a.Name.Local] = a.Value
				}
			}
			switch v.Name.Local {
			case "Default":
				types[attrs["Extension"]] = attrs["ContentType"] != ""
			case "Override":
				part := strings.TrimPrefix(attrs["PartName"], "/")
				if parts[part] == nil || overrides[part] || attrs["ContentType"] == "" {
					input.Close()
					return bad(name)
				}
				overrides[part] = true
			case "Relationship":
				id, target := attrs["Id"], attrs["Target"]
				dst := path.Join(path.Dir(host), target)
				if ext != "rels" || id == "" || rels[host][id] != "" || attrs["TargetMode"] != "" || strings.ContainsAny(target, ":\\") || parts[dst] == nil {
					input.Close()
					return bad(name)
				}
				rels[host][id] = dst
				reachable[dst] = true
			case "sldId":
				if name != "ppt/presentation.xml" || slideIDs[attrs["id"]] {
					input.Close()
					return bad(name)
				}
				slideIDs[attrs["id"]] = true
				order = append(order, attrs["r:id"])
			case "spTree":
				treeDepth = depth
			case "cNvPr":
				id, label := attrs["id"], attrs["name"]
				n, e := strconv.Atoi(id)
				if e != nil || n <= 0 || ids[id] || strings.HasPrefix(label, "!!") && names[label] {
					input.Close()
					return bad(name)
				}
				ids[id], names[label] = true, true
				// The timing target must be a shape in the slide's own
				// spTree, not a member of an intervening grpSp.
				if treeDepth > 0 && depth == treeDepth+3 {
					topLevel[id] = true
				}
			case "stCxn", "endCxn":
				connectors = append(connectors, attrs["id"])
			case "cTn":
				id := attrs["id"]
				n, e := strconv.Atoi(id)
				if e != nil || n <= 0 || timeIDs[id] {
					input.Close()
					return bad(name)
				}
				timeIDs[id] = true
			case "tn":
				timeRefs = append(timeRefs, attrs["val"])
			case "spTgt", "bldP":
				if !topLevel[attrs["spid"]] {
					input.Close()
					return bad(name)
				}
			}
		}
		input.Close()
		if roots != 1 || depth != 0 {
			return bad(name)
		}
		for _, id := range timeRefs {
			if !timeIDs[id] {
				return bad(name)
			}
		}
		for _, id := range connectors {
			if !ids[id] {
				return bad(name)
			}
		}
	}
	for name, list := range refs {
		for _, id := range list {
			if rels[name][id] == "" {
				return bad(name)
			}
		}
	}
	if len(order) != expected || slides != expected || rels[""]["rId1"] != "ppt/presentation.xml" {
		return bad("ppt/presentation.xml")
	}
	for i, id := range order {
		want := fmt.Sprintf("ppt/slides/slide%d.xml", i+1)
		if rels["ppt/presentation.xml"][id] != want || !overrides[want] || rels[want]["rId1"] != "ppt/slideLayouts/slideLayout1.xml" {
			return bad(want)
		}
	}
	for name := range parts {
		if name == "[Content_Types].xml" {
			continue
		}
		ext := strings.TrimPrefix(path.Ext(name), ".")
		if (!overrides[name] && !types[ext]) || (ext != "rels" && !reachable[name]) {
			return bad(name)
		}
	}
	return nil
}
