package exporter

import (
	"fmt"
	"strings"
)

func (s *officeSlide) media(o *OfficeObject) string {
	s.movies = append(s.movies, o)
	return fmt.Sprintf(`<p:nvPr><a:videoFile r:link="%s"/><p:extLst><p:ext uri="{DAA4B4D4-6D71-4841-9C94-3DE7FCFB9230}"><p14:media xmlns:p14="http://schemas.microsoft.com/office/powerpoint/2010/main" r:embed="%s"/></p:ext></p:extLst></p:nvPr>`, o.MovieRef, o.MediaRef)
}
func (s *officeSlide) timing() string {
	if len(s.movies) == 0 {
		return ""
	}
	var contents strings.Builder
	for i, o := range s.movies {
		delay := "indefinite"
		if o.Autoplay {
			delay = "0"
		}
		fmt.Fprintf(&contents, `<p:video><p:cMediaNode vol="80000"><p:cTn id="%d" fill="hold" display="0"><p:stCondLst><p:cond delay="%s"/></p:stCondLst></p:cTn><p:tgtEl><p:spTgt spid="%d"/></p:tgtEl></p:cMediaNode></p:video>`, i+2, delay, o.ShapeID)
	}
	return `<p:timing><p:tnLst><p:par><p:cTn id="1" dur="indefinite" restart="never" nodeType="tmRoot"><p:childTnLst>` + contents.String() + `</p:childTnLst></p:cTn></p:par></p:tnLst></p:timing>`
}
