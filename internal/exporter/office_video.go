package exporter

import "fmt"

func (s *officeSlide) media(o *OfficeObject) string {
	s.movies = append(s.movies, o)
	return fmt.Sprintf(`<p:nvPr><a:videoFile r:link="%s"/><p:extLst><p:ext uri="{DAA4B4D4-6D71-4841-9C94-3DE7FCFB9230}"><p14:media xmlns:p14="http://schemas.microsoft.com/office/powerpoint/2010/main" r:embed="%s"/></p:ext></p:extLst></p:nvPr>`, o.MovieRef, o.MediaRef)
}
