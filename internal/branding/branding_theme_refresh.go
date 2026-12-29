package branding

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
)

// releasedSystemBrandingDefaults is the canonical SHA-256 (see
// canonicalBrandingHash) of every system theme payload that was ever seeded:
// each released version of the defaults in this file, plus the copies the
// seeder wrote when it renamed the legacy maintainerd-light/-dark themes.
//
// A stored system theme that still hashes to one of these was never edited,
// so it can safely take the current default (UIX-211). Anything else was edited
// by an admin and is left alone. When the defaults change, append the new
// hash here: TestReleasedSystemBrandingDefaults_IncludeCurrent fails until you do.
var releasedSystemBrandingDefaults = map[string][]string{
	"default": {
		"28bda6203c4d9a75e8a555d8b55d416807b4cfb9ed4278992d458386c74618a5", // 3aa9d6fd
		"cc074f11f332edb709723ff5a852b328002bd78e9219ea3dd56141dd0d8412bc", // d1a8a9f5
		"502cd31e2e6d0d73306822f7c35195ecb82f427f6e7da66d8968acf427b107a9", // 2b46fe6d
		"c4ec99bb4cb9d2afcf83ae4ab43370da9cab93a889ec6018d5347ff70b3b79c1", // bd7f46d7
		"0e7d57c3b126cfc4a75970ebf38dfa12f564822bf56794ac9d40a8146f998127", // UIX-201/205/206 rebalance
		"5550d3366b87785e6498e55e9e6db0903bab996ef7d5f61801828c1fc8be7d45", // UIX-327 lighter control borders
		"b9462b017e1ced440ec334d45b6923b0bd0e58d03652a560197b078792fd947d", // UIX-387 only what the theme changes
	},
	"light": {
		"daaf9cb9a57d2ed509b72e56aaea36cae747b79ec3e9ebfd5f52c1d73e3f6ffc", // 3aa9d6fd
		"835e77f12d79d345b45aff6f1e9f97b14b51a43c76a70bde905195df734fd9d2", // d1a8a9f5
		"f39a7067211b721b651c970f3c3117f0c4602f4abb5855eda426e0c05d2b9611", // 2b46fe6d
		"d2f8c8472146b362db6c72267029a83dd3c55944ada674fd10bc5487be2624a5", // bd7f46d7
		"34dcaa6e7c5069ed56fa2961e80e7002a7443f64fa51246b6820efa1222b94da", // legacy rename copy
		"b6b1df5aa65c627c0edf703c2d22979eac542207d14e53831eeb4ddc1ec6f216", // UIX-201/205/206 rebalance
		"5e5a9d509839b18a0fdf8a3145ab7de1e24b085c8ff529fe3f803a57d0a18282", // UIX-327 lighter control borders
		"d9f5be7a405e072a46079a2d1320fbedd93c41263e74e1ca7cdcde8c87315288", // UIX-387 only what the theme changes
	},
	"dark": {
		"d5aac794444a4ca1935e1e712231eb076883d5ad5f8ea6add7df557ccca754ae", // 3aa9d6fd
		"2081c12e230921192708720b5078df089162a563d5a33ecc3cc5e8540a312f79", // d1a8a9f5
		"7d2c746c6cd8bbc42021bed6d39ba810e53d240ff0219da7bd535fc9abc07764", // 2b46fe6d
		"647a251f6d1b45a9799f6bc199620073089a20859b17ebd680bb277d20ab3a71", // bd7f46d7
		"aab8ab2132333d7e439332e759631419274c9144d267b6b69853b4df86941356", // legacy rename copy
		"b29a8466a0a838b6a137f097a80253733c7548847aa8892403777a122cd4e910", // UIX-201/205/206 rebalance
		"c890d6d6c1bf9824d87b2c51a4e1e3bb44b62afbdb4d514b828c288ea225f282", // UIX-327 lighter control borders
		"4d9614dace86d3c05d1404cc432cae459b113c6d048bc71982a8f13d08ae42d2", // UIX-387 only what the theme changes
	},
}

// canonicalBrandingHash hashes metadata independent of key order and
// whitespace (Postgres jsonb reorders keys), or returns false for invalid JSON.
func canonicalBrandingHash(metadata []byte) (string, bool) {
	var v any
	if err := json.Unmarshal(metadata, &v); err != nil {
		return "", false
	}
	canonical, err := json.Marshal(v)
	if err != nil {
		return "", false
	}
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), true
}

// OutdatedSystemBrandingDefault reports whether a stored system theme is an
// unedited, older released default, and returns the current default to write.
// It returns false for the current default, for edited themes and for names
// that are not system themes.
func OutdatedSystemBrandingDefault(name string, stored []byte) (string, bool) {
	var current string
	for _, theme := range SystemBrandingThemeDefaults() {
		if theme.Name == name {
			current = theme.Metadata
		}
	}
	if current == "" {
		return "", false
	}
	storedHash, ok := canonicalBrandingHash(stored)
	if !ok {
		return "", false
	}
	currentHash, _ := canonicalBrandingHash([]byte(current))
	if storedHash == currentHash || !slices.Contains(releasedSystemBrandingDefaults[name], storedHash) {
		return "", false
	}
	return current, true
}
