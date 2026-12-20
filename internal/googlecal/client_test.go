package googlecal_test

import (
	"strings"
	"testing"

	"github.com/Xeei/PersonalSpace/internal/googlecal"
)

func TestDesktopClientFileGivesClientIDAndSecret(t *testing.T) {
	file := `{"installed":{"client_id":"123-abc.apps.googleusercontent.com","project_id":"ps",
		"auth_uri":"https://accounts.google.com/o/oauth2/auth","token_uri":"https://oauth2.googleapis.com/token",
		"client_secret":"GOCSPX-secret","redirect_uris":["http://localhost"]}}`

	client, err := googlecal.ParseClientFile([]byte(file))
	if err != nil {
		t.Fatal(err)
	}
	if client.ID != "123-abc.apps.googleusercontent.com" || client.Secret != "GOCSPX-secret" {
		t.Errorf("client = %+v, want the file's ID and secret", client)
	}
}

func TestClientFileThatIsNotADesktopClientIsAClearError(t *testing.T) {
	cases := map[string]struct {
		file string
		want string
	}{
		"web application client": {
			file: `{"web":{"client_id":"1.apps.googleusercontent.com","client_secret":"s"}}`,
			want: "Desktop app",
		},
		"other JSON": {
			file: `{"type":"service_account","client_email":"x@y.iam.gserviceaccount.com"}`,
			want: "Desktop app",
		},
		"not JSON": {
			file: "hello",
			want: "not a Google OAuth client JSON file",
		},
		"missing secret": {
			file: `{"installed":{"client_id":"1.apps.googleusercontent.com"}}`,
			want: "client_secret",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := googlecal.ParseClientFile([]byte(tc.file))
			if err == nil {
				t.Fatal("ParseClientFile() error = nil, want an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %q", err, tc.want)
			}
		})
	}
}
