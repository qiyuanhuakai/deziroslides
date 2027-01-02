package lessonpacks

import "github.com/qiyuanhuakai/deziroslides/core/contract"

// Slug is the compatibility map for existing example names.
func Slug(alias string) string {
	switch alias {
	case "sine", "linear", "tangent", "rearrange", "curve":
		return "mathematics"
	case "sort", "sortCompare":
		return "computer-science"
	case "spring", "vortex":
		return "physics"
	case "gallery", "waves", "contours", "layers":
		return "motion"
	case "gridRule":
		return "data-visualization"
	case "geometry", "explore", "traversal", "typst", "route", "flow", "comparison", "matrix", "summary", "camera":
		return "academic"
	}
	return ""
}
func Missing(slug string) error {
	e := contract.Error("missing_dependency", "org.deziro."+slug, "Missing org.deziro."+slug+". Import the local package with dzs package install "+slug+".dzsp")
	e.Missing = []string{"org.deziro." + slug}
	e.Hint = "dzs package install " + slug + ".dzsp"
	return e
}
