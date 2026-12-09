package bot

import "testing"

func TestAdminLaunchURL(t *testing.T) {
 for _, raw := range []string{"","http://example.com","https://user@example.com","https://example.com/path","https://example.com?token=abc","https://example.com#admin"} {
  if adminLaunchURL(raw) != "" { t.Fatalf("unexpected accepted URL %q",raw) }
 }
 if adminLaunchURL("https://control.example.com") != "https://control.example.com" { t.Fatal("valid HTTPS origin rejected") }
}
