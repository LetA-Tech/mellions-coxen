// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strconv"
	"time"

	"github.com/LetA-Tech/mellions-coxen/internal/secretread"
)

// secretEntry is the reviewed record behind one admitted Bash command.
type secretEntry struct {
	Doc     string // 12 lowercase hex: the sha256 prefix of the source document
	Block   int    // 1-based number of the fenced block in that document
	Expires string // YYYY-MM-DD; admits only before that date at 00:00Z
}

// secretAdmitted holds the Bash commands the credential guard admits. A key is
// the lowercase hex sha256 of the command's exact bytes and matches whole or
// not at all. Each entry is one line added by a reviewed change.
//
// The reviewer recomputes a key from the block's exact bytes in the source
// document named by Doc. The hash a denial prints covers whatever text was
// submitted, so it is for comparison only and never the source of a key.
var secretAdmitted = map[string]secretEntry{
	"896efce79140edee609ab5106d29ffc9b05e161f80dd3d4c91693cd48dc05687": {Doc: "f99207f03d6d", Block: 1, Expires: "2027-01-15"},
	"639518bf61b2a844d6413cce004d46f9b2418d07ab1eac41927473c0580bf3f1": {Doc: "f99207f03d6d", Block: 2, Expires: "2027-01-15"},
	"e63a243fc1f1d12123c75942e57a5a153462e181db59864c46461515c022d534": {Doc: "f99207f03d6d", Block: 3, Expires: "2027-01-15"},
	"70eba7969c61aa4b6ea890283d3bc63a256d2b04342dcb81c414a8391f32bf17": {Doc: "f99207f03d6d", Block: 4, Expires: "2027-01-15"},
	"530b6b991b333a3e458dd974ccb4c056eb65359c9f0c8291c19f89103836ad78": {Doc: "f99207f03d6d", Block: 5, Expires: "2027-01-15"},
	"8fc1eee09ba8df82772c515caa812056c5c4eea473c359da2036239011d2a7e2": {Doc: "f99207f03d6d", Block: 6, Expires: "2027-01-15"},
	"fa5eff2ea330e10862db08751b2084a711d996c1cfd058840276ac8c3575e6da": {Doc: "f99207f03d6d", Block: 7, Expires: "2027-01-15"},
	"c9e74ca9c95eb36374848f9b38434e490a2375c7414945590de31ee86bb166a8": {Doc: "f99207f03d6d", Block: 8, Expires: "2027-01-15"},
	"0a3e5288ab0e99fd428883ab5dd5bae4bd3d408cd406e3371fbd1b9343de4685": {Doc: "c4dd1d19cd62", Block: 1, Expires: "2027-01-15"},
	"60eba6fd9825f57e1b6fcc58eeb2be717313057ccc1fc8b7bcddbd04a98af88d": {Doc: "c4dd1d19cd62", Block: 2, Expires: "2027-01-15"},
	"53c8c8251d7faddd9fa79379563685e3a877f77106a96eadffb3174d705d7fb5": {Doc: "c4dd1d19cd62", Block: 3, Expires: "2027-01-15"},
	"54fa20afa08c631e54e6c3530986c4fc1e20574b0778218203c2da0b269e5b6c": {Doc: "c4dd1d19cd62", Block: 4, Expires: "2027-01-15"},
	"e91fd9713ff3407fc1f5f6f54cc74ca4ce0606d53b6fc8b2ac460e24ba54341e": {Doc: "1e490371526f", Block: 1, Expires: "2027-01-15"},
	"d520923a476805ba26afd12995de91f3af86578d80ad981ca9ee94783c7afdc3": {Doc: "1e490371526f", Block: 2, Expires: "2027-01-15"},
	"80bcaafb499a9ff6d833844bd9549a11122fc1463b8eebf6697bbe8a0a7e03b8": {Doc: "1e490371526f", Block: 3, Expires: "2027-01-15"},
	"ef3653f19be7ae324133df84df6f60008a4d3b5f17069bc767fe9001c0241e72": {Doc: "1e490371526f", Block: 4, Expires: "2027-01-15"},
	"c6515115a841f448d2ec94a4d22101effbc9347b2c36a66a6c0bc658d25899b4": {Doc: "1e490371526f", Block: 5, Expires: "2027-01-15"},
	"84e4819f6e393eaade57235935b48cee77b06eaf7c2233a6b3c685e75c3e18de": {Doc: "1e490371526f", Block: 6, Expires: "2027-01-15"},
	"59835a474106c9baff0237ee1d5aa641170a0ae66dfc260dc2aadea2c25291b1": {Doc: "1e490371526f", Block: 7, Expires: "2027-01-15"},
	"e6d8b76df08ea6f367dc6f2d365c4563d95eddcccf892fc402f30581309571fa": {Doc: "1e490371526f", Block: 8, Expires: "2027-01-15"},
	"842ee56d1e716555868e0206d15f088d0ac36e900c9c2183163e02b0deeacdb5": {Doc: "1e490371526f", Block: 9, Expires: "2027-01-15"},
	"b9f718a77089b6caa59991038dc344f7de7b97ca206861dda761a7af0f3f11b0": {Doc: "1e490371526f", Block: 10, Expires: "2027-01-15"},
	"728e372f37bcf02fba048762863c40be2ffa3e5657f30420a6a18e6dc69df6c2": {Doc: "1e490371526f", Block: 11, Expires: "2027-01-15"},
	"8791051fbd3bc4b8ec77ec00ed6d389d6fc08f893e6f930674b01a15524e03bb": {Doc: "1e490371526f", Block: 12, Expires: "2027-01-15"},
	"e12bd5a2efa75432383ebd2679e1c53556f8fcfb16447b48bd4b76066fa6cdb5": {Doc: "1e490371526f", Block: 13, Expires: "2027-01-15"},
	"782a0555b677f81407c1c4b8d0aa119a92a1c1fcd5c1268d970f2ed574831bb4": {Doc: "1e490371526f", Block: 14, Expires: "2027-01-15"},
	"00d0a97f0b536e9b645bc5f685eafc7d43353b4207c07c39bb81bd3a84443f35": {Doc: "b2d96ab28551", Block: 1, Expires: "2027-01-15"},
	"da4061efcabe60ef4e7992fa00246e9bb7a0d0d2eebcfe84804becdf7e902188": {Doc: "b2d96ab28551", Block: 2, Expires: "2027-01-15"},
	"f5583096015922ce3a85facd86bcd75875ccee89458cb1e5736d948626064a1b": {Doc: "b2d96ab28551", Block: 3, Expires: "2027-01-15"},
	"22a9c8dd1d3d76d15eda2cad80ffb3e284e15b0a73c6dda9d231b5907e0d8cba": {Doc: "b2d96ab28551", Block: 4, Expires: "2027-01-15"},
	"6f7045d2148bf07b6342d2738c17d3ae7e4904b81899f70d0148eab8465d26ad": {Doc: "b2d96ab28551", Block: 5, Expires: "2027-01-15"},
	"90ca9a922883dede75878fab2cbc0365061651d67d6ee1de27f1301828a9dcb4": {Doc: "b2d96ab28551", Block: 6, Expires: "2027-01-15"},
	"664c6bd08ae0149734bc852983b86f76722a787a3a81af672b71164c16ee5f2e": {Doc: "b2d96ab28551", Block: 7, Expires: "2027-01-15"},
	"ae8b7bf37405051ebc5ce4bde56705d09d4a34a38b21abbb4f8fe8f24f2e7014": {Doc: "b2d96ab28551", Block: 8, Expires: "2027-01-15"},
	"0d6fc45c286f78f0f5d4f10f42027837cd2ebed239c13a6282558b10751d39e4": {Doc: "b2d96ab28551", Block: 9, Expires: "2027-01-15"},
	"fcc3f8b295fd730048b85152abff59ef4a69d09fff531d04a16e0c766038250c": {Doc: "b2d96ab28551", Block: 10, Expires: "2027-01-15"},
	"7c1e9f07cb1f4fa7c6c30885e7d2a3f47bab8b257ad48f94decdde711db280f7": {Doc: "b2d96ab28551", Block: 11, Expires: "2027-01-15"},
	"2bc899c32b6db44b83abeb84ea62048c2f41b904f0b84d9ffaf926c629c1cb03": {Doc: "b2d96ab28551", Block: 12, Expires: "2027-01-15"},
	"bf292727d33ad78735758d3aa860ca8a9e0aa3003dc219cb52c91e3c339480aa": {Doc: "b2d96ab28551", Block: 13, Expires: "2027-01-15"},
}

var secretNow = time.Now

// secretLookup hashes command as it arrived. It reports the entry for that hash
// and whether the entry admits the command now.
func secretLookup(command string) (hash string, e secretEntry, found, live bool) {
	sum := sha256.Sum256([]byte(command))
	hash = hex.EncodeToString(sum[:])
	e, found = secretAdmitted[hash]
	if !found {
		return hash, e, false, false
	}
	exp, err := time.Parse(time.DateOnly, e.Expires)
	return hash, e, true, err == nil && secretNow().Before(exp)
}

// emitSecretAdmitted records an admission as context for the session. It never
// carries a permission decision, so the runtime's own permissions still apply.
func emitSecretAdmitted(hash string, e secretEntry, findings []secretread.Finding) error {
	text := "mellions secret-check admitted this command by an exact sha256 entry: sha256=" + hash +
		" doc=" + e.Doc + " block=" + strconv.Itoa(e.Block) + " expires=" + e.Expires + ".\n" +
		"Without the entry it is denied for:\n\n" + secretReasons(findings)
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName": preToolUseEvent, "additionalContext": text}})
}
