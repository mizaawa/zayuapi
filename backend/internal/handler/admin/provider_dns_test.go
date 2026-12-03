package admin

import (
	"context"
	"github.com/stretchr/testify/require"
	"net/netip"
	"testing"
)

func TestProviderDialAddressesFakeIP(t *testing.T) {
	fake := netip.MustParseAddr("198.18.0.12")
	v4 := netip.MustParseAddr("1.1.1.1")
	v6 := netip.MustParseAddr("2606:4700:4700::1111")
	private := netip.MustParseAddr("192.168.0.1")
	for _, tc := range []struct {
		name, host     string
		system, public []netip.Addr
		queries        int
		err            error
	}{
		{"public", "api.example.com", []netip.Addr{v4, v6}, nil, 0, nil},
		{"synthetic", "example.com", []netip.Addr{fake}, []netip.Addr{v4, v6}, 1, nil},
		{"literal", "198.18.0.12", []netip.Addr{fake}, nil, 0, errProviderUnsafeAddress},
		{"private name", "site.lan", []netip.Addr{fake}, nil, 0, errProviderUnsafeAddress},
		{"mixed synthetic", "example.com", []netip.Addr{v4, fake}, nil, 0, errProviderUnsafeAddress},
		{"mixed private", "example.com", []netip.Addr{fake, private}, nil, 0, errProviderUnsafeAddress},
		{"unusable resolved set", "example.com", []netip.Addr{fake}, []netip.Addr{v4, private}, 1, errProviderUnsafeAddress},
		{"unsuccessful lookup", "example.com", []netip.Addr{fake}, nil, 1, errProviderDNS},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("SUB2API_PROVIDER_FAKE_IP_DNS", "")
			calls := 0
			got, err := providerDialAddresses(t.Context(), tc.host, tc.system, func(context.Context, string) ([]netip.Addr, error) { calls++; return tc.public, nil })
			require.Equal(t, tc.queries, calls)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
				require.Empty(t, got)
				return
			}
			require.NoError(t, err)
			if tc.queries == 0 {
				require.Equal(t, tc.system, got)
			} else {
				require.Equal(t, tc.public, got)
			}
		})
	}
	t.Setenv("SUB2API_PROVIDER_FAKE_IP_DNS", "off")
	_, err := providerDialAddresses(t.Context(), "example.com", []netip.Addr{fake}, nil)
	require.ErrorIs(t, err, errProviderUnsafeAddress)
}
