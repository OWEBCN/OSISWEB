package member

import "testing"

func TestBoundedInt(t *testing.T) {
	tests := []struct {
		name string
		raw string
		fallback, min, max int
		want int
		wantErr bool
	}{
		{name:"default", raw:"", fallback:25, min:1, max:100, want:25},
		{name:"minimum", raw:"1", min:1, max:100, want:1},
		{name:"maximum", raw:"100", min:1, max:100, want:100},
		{name:"below minimum", raw:"0", min:1, max:100, wantErr:true},
		{name:"above maximum", raw:"101", min:1, max:100, wantErr:true},
		{name:"not integer", raw:"many", min:1, max:100, wantErr:true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := boundedInt(tt.raw, tt.fallback, tt.min, tt.max)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error=%v, wantErr=%v", err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestValidUUID(t *testing.T) {
	if !validUUID("00000000-0000-4000-8000-000000000001") {
		t.Fatal("valid UUID rejected")
	}
	for _, value := range []string{"", "not-a-uuid", "00000000-0000-0000-0000-00000000000z", "00000000000040008000000000000001"} {
		if validUUID(value) {
			t.Errorf("invalid UUID accepted: %q", value)
		}
	}
}
