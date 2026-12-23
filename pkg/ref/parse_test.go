package ref

import (
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    Reference
		wantErr bool
	}{
		{
			name:  "full reference",
			input: "s3://my-bucket/myapp:v1.0",
			want:  Reference{Scheme: "s3", Bucket: "my-bucket", Image: "myapp", Tag: "v1.0"},
		},
		{
			name:  "nested path",
			input: "s3://my-bucket/org/myapp:v1.0",
			want:  Reference{Scheme: "s3", Bucket: "my-bucket", Image: "org/myapp", Tag: "v1.0"},
		},
		{
			name:  "no tag defaults to latest",
			input: "s3://my-bucket/myapp",
			want:  Reference{Scheme: "s3", Bucket: "my-bucket", Image: "myapp", Tag: "latest"},
		},
		{
			name:  "sha256 digest",
			input: "s3://my-bucket/myapp@sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
			want:  Reference{Scheme: "s3", Bucket: "my-bucket", Image: "myapp", Digest: "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"},
		},
		{
			name:  "local reference",
			input: "local://mystore/myapp:v1.0",
			want:  Reference{Scheme: "local", Bucket: "mystore", Image: "myapp", Tag: "v1.0"},
		},
		{
			name:  "local relative ./path",
			input: "local://./my-store/myapp:v1.0",
			want:  Reference{Scheme: "local", Bucket: "./my-store", Image: "myapp", Tag: "v1.0"},
		},
		{
			name:  "local relative ./path nested image",
			input: "local://./my-store/org/myapp:v1.0",
			want:  Reference{Scheme: "local", Bucket: "./my-store", Image: "org/myapp", Tag: "v1.0"},
		},
		{
			// Absolute local roots are supported (previously rejected as "empty bucket").
			// The storage root is a single leading component, mirroring the relative form.
			name:  "local absolute /path",
			input: "local:///store/myapp:v1.0",
			want:  Reference{Scheme: "local", Bucket: "/store", Image: "myapp", Tag: "v1.0"},
		},
		{
			name:  "local absolute /path nested image",
			input: "local:///store/org/myapp:v1.0",
			want:  Reference{Scheme: "local", Bucket: "/store", Image: "org/myapp", Tag: "v1.0"},
		},
		{
			name:  "local relative ../path",
			input: "local://../store/myapp:v1.0",
			want:  Reference{Scheme: "local", Bucket: "../store", Image: "myapp", Tag: "v1.0"},
		},
		{
			name:    "trailing colon empty tag",
			input:   "s3://my-bucket/myapp:",
			wantErr: true,
		},
		{
			name:    "trailing at empty digest",
			input:   "s3://my-bucket/myapp@",
			wantErr: true,
		},
		{
			name:  "gs reference",
			input: "gs://my-bucket/myapp:v1.0",
			want:  Reference{Scheme: "gs", Bucket: "my-bucket", Image: "myapp", Tag: "v1.0"},
		},
		{
			name:  "gs reference no tag defaults to latest",
			input: "gs://my-bucket/myapp",
			want:  Reference{Scheme: "gs", Bucket: "my-bucket", Image: "myapp", Tag: "latest"},
		},
		{
			name:  "az reference",
			input: "az://my-container/myapp:v1.0",
			want:  Reference{Scheme: "az", Bucket: "my-container", Image: "myapp", Tag: "v1.0"},
		},
		{
			name:  "az reference no tag defaults to latest",
			input: "az://my-container/myapp",
			want:  Reference{Scheme: "az", Bucket: "my-container", Image: "myapp", Tag: "latest"},
		},
		{
			name:    "missing bucket",
			input:   "s3:///myapp:v1.0",
			wantErr: true,
		},
		{
			name:    "missing image",
			input:   "s3://my-bucket/",
			wantErr: true,
		},
		{
			name:    "invalid scheme",
			input:   "http://my-bucket/myapp:v1.0",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Parse(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestReference_S3Prefix(t *testing.T) {
	ref := Reference{Bucket: "my-bucket", Image: "myapp", Tag: "v1.0"}
	want := "myapp/v1.0"
	if got := ref.S3Prefix(); got != want {
		t.Errorf("S3Prefix() = %q, want %q", got, want)
	}
}

func TestReference_String(t *testing.T) {
	ref := Reference{Scheme: "s3", Bucket: "my-bucket", Image: "myapp", Tag: "v1.0"}
	want := "s3://my-bucket/myapp:v1.0"
	if got := ref.String(); got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestReference_StringLocal(t *testing.T) {
	ref := Reference{Scheme: "local", Bucket: "mystore", Image: "myapp", Tag: "v1.0"}
	want := "local://mystore/myapp:v1.0"
	if got := ref.String(); got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

// TestParse_RejectsTraversal locks down the guard behind the confirmed
// data-loss bug: a tag or image component of ".." escaped the manifests
// prefix, so "s3lo delete local://./store/app:.." deleted every image in
// the store and reported success.
func TestParse_RejectsTraversal(t *testing.T) {
	for _, raw := range []string{
		"s3://bucket/app:..",
		"s3://bucket/app:.",
		"s3://bucket/../app:v1",
		"s3://bucket/..:v1",
		"s3://bucket/org/../app:v1",
		"s3://bucket/org/./app:v1",
		"local://./store/app:..",
		"local://./store/../app:v1",
		"s3://bucket/app:v1/../../etc",
		"s3://bucket/app:.wh.x/..",
	} {
		if got, err := Parse(raw); err == nil {
			t.Errorf("Parse(%q) = %+v, want error", raw, got)
		}
	}
}

func TestParse_RejectsMalformedDigest(t *testing.T) {
	// pull.go called Digest.Encoded() on these, which panics without a colon.
	for _, raw := range []string{
		"s3://bucket/app@deadbeef",
		"s3://bucket/app@sha256:",
		"s3://bucket/app@sha256:xyz",
		"s3://bucket/app@:abc",
		"s3://bucket/app@sha256:../../etc/passwd",
	} {
		if got, err := Parse(raw); err == nil {
			t.Errorf("Parse(%q) = %+v, want error", raw, got)
		}
	}
}

func TestParse_AcceptsLegitimate(t *testing.T) {
	// The guard must not reject ordinary references.
	for _, raw := range []string{
		"s3://bucket/app:v1.0",
		"s3://bucket/org/team/app:v1.0-rc.1_build",
		"s3://bucket/app@sha256:" + strings70hex(),
		"local://./store/app:latest",
		"s3://bucket/app.with.dots:tag.with.dots",
	} {
		if _, err := Parse(raw); err != nil {
			t.Errorf("Parse(%q) unexpected error: %v", raw, err)
		}
	}
}

func strings70hex() string {
	return "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
}

func TestSplitLocalRoot(t *testing.T) {
	cases := []struct{ in, root, rest string }{
		{"/var/lib/store//org/app:v1", "/var/lib/store", "org/app:v1"},
		{"./a/b//app:v1", "./a/b", "app:v1"},
		{"/var/lib/store//", "/var/lib/store", ""},
		{"/store/app:v1", "/store", "app:v1"},
		{"./store/org/app", "./store", "org/app"},
		{"store/app", "store", "app"},
		{"./store", "./store", ""},
	}
	for _, c := range cases {
		if root, rest, _ := SplitLocalRoot(c.in); root != c.root || rest != c.rest {
			t.Errorf("SplitLocalRoot(%q) = %q, %q; want %q, %q", c.in, root, rest, c.root, c.rest)
		}
	}
	for _, raw := range []string{"local:///var/lib/store//org/app:v1", "local://./store/app:v1", "s3://b/org/app:v1"} {
		r, err := Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if r.String() != raw {
			t.Errorf("round trip of %q gave %q", raw, r.String())
		}
	}
}
