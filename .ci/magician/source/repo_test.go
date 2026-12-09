package source

import "testing"

func TestControllerURL(t *testing.T) {
	tests := []struct {
		name     string
		username string
		token    string
		repo     *Repo
		want     string
	}{
		{
			name:     "with token and default owner",
			username: "modular-magician",
			token:    "secret-token",
			repo:     &Repo{Name: "terraform-provider-google"},
			want:     "https://modular-magician:secret-token@github.com/modular-magician/terraform-provider-google",
		},
		{
			name:     "with token and explicit owner",
			username: "modular-magician",
			token:    "secret-token",
			repo:     &Repo{Owner: "hashicorp", Name: "terraform-provider-google-beta"},
			want:     "https://modular-magician:secret-token@github.com/hashicorp/terraform-provider-google-beta",
		},
		{
			name:     "without token and default owner",
			username: "hashicorp",
			token:    "",
			repo:     &Repo{Name: "terraform-provider-google-beta"},
			want:     "https://github.com/hashicorp/terraform-provider-google-beta",
		},
		{
			name:     "without token and explicit owner",
			username: "modular-magician",
			token:    "",
			repo:     &Repo{Owner: "hashicorp", Name: "terraform-provider-google"},
			want:     "https://github.com/hashicorp/terraform-provider-google",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctlr := NewController("/gopath", tc.username, tc.token, nil)
			if got := ctlr.URL(tc.repo); got != tc.want {
				t.Errorf("Controller.URL() = %q, want %q", got, tc.want)
			}
		})
	}
}
