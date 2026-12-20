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
	"896efce79140edee609ab5106d29ffc9b05e161f80dd3d4c91693cd48dc05687": {Doc: "aa613e9e8305", Block: 1, Expires: "2027-01-15"},
	"639518bf61b2a844d6413cce004d46f9b2418d07ab1eac41927473c0580bf3f1": {Doc: "aa613e9e8305", Block: 2, Expires: "2027-01-15"},
	"34a73ee08bf02640e1a37cfdbf9a4641f0b6db63d25f9dcadc2f2f51a6d912a1": {Doc: "aa613e9e8305", Block: 3, Expires: "2027-01-15"},
	"70eba7969c61aa4b6ea890283d3bc63a256d2b04342dcb81c414a8391f32bf17": {Doc: "aa613e9e8305", Block: 4, Expires: "2027-01-15"},
	"530b6b991b333a3e458dd974ccb4c056eb65359c9f0c8291c19f89103836ad78": {Doc: "aa613e9e8305", Block: 5, Expires: "2027-01-15"},
	"8fc1eee09ba8df82772c515caa812056c5c4eea473c359da2036239011d2a7e2": {Doc: "aa613e9e8305", Block: 6, Expires: "2027-01-15"},
	"fa5eff2ea330e10862db08751b2084a711d996c1cfd058840276ac8c3575e6da": {Doc: "aa613e9e8305", Block: 7, Expires: "2027-01-15"},
	"c9e74ca9c95eb36374848f9b38434e490a2375c7414945590de31ee86bb166a8": {Doc: "aa613e9e8305", Block: 8, Expires: "2027-01-15"},
	"51e3706b3d20169828f2bfec6be44e0c43f014bd9553b3342b1feacc89ad0bd7": {Doc: "8fb7ab19a03c", Block: 1, Expires: "2027-01-15"},
	"60eba6fd9825f57e1b6fcc58eeb2be717313057ccc1fc8b7bcddbd04a98af88d": {Doc: "8fb7ab19a03c", Block: 2, Expires: "2027-01-15"},
	"53c8c8251d7faddd9fa79379563685e3a877f77106a96eadffb3174d705d7fb5": {Doc: "8fb7ab19a03c", Block: 3, Expires: "2027-01-15"},
	"54fa20afa08c631e54e6c3530986c4fc1e20574b0778218203c2da0b269e5b6c": {Doc: "8fb7ab19a03c", Block: 4, Expires: "2027-01-15"},
	"e91fd9713ff3407fc1f5f6f54cc74ca4ce0606d53b6fc8b2ac460e24ba54341e": {Doc: "aa679a087766", Block: 1, Expires: "2027-01-15"},
	"d520923a476805ba26afd12995de91f3af86578d80ad981ca9ee94783c7afdc3": {Doc: "aa679a087766", Block: 2, Expires: "2027-01-15"},
	"c2fa94e48ff521db3b933d76a352c56183515650151e1b54129e8f8cc93bdc93": {Doc: "aa679a087766", Block: 3, Expires: "2027-01-15"},
	"6c86e5a553419b4dce4ba76feb12addb9ecfeba22f624e8bfe62465757874d29": {Doc: "aa679a087766", Block: 4, Expires: "2027-01-15"},
	"c6515115a841f448d2ec94a4d22101effbc9347b2c36a66a6c0bc658d25899b4": {Doc: "aa679a087766", Block: 5, Expires: "2027-01-15"},
	"84e4819f6e393eaade57235935b48cee77b06eaf7c2233a6b3c685e75c3e18de": {Doc: "aa679a087766", Block: 6, Expires: "2027-01-15"},
	"ae304dbbf6c856e718465b64cbb95bc3bb402a589b24cd0a94e8cf67be0c405e": {Doc: "aa679a087766", Block: 7, Expires: "2027-01-15"},
	"69ce53145dbcfb70f62867d313ffa3abeb8cd87e073ba135e26157435f542acd": {Doc: "aa679a087766", Block: 8, Expires: "2027-01-15"},
	"20109214f711f6eb15f4be4c68381de2032f2480cf8ea1aa394c7eaf45be2c40": {Doc: "aa679a087766", Block: 9, Expires: "2027-01-15"},
	"abbf40ce9b86489226bf6ed6ee334624dc8ab049509530451b5be5239904a849": {Doc: "aa679a087766", Block: 10, Expires: "2027-01-15"},
	"56213293150b0e43f02f0dd9ddc87de965291d7df97ee9ce2c775b2a72f49a0e": {Doc: "aa679a087766", Block: 11, Expires: "2027-01-15"},
	"49a413c95b1c2fe6a8f1c7423f45cf8b922050af28edf4ed6ff159571e748edb": {Doc: "aa679a087766", Block: 12, Expires: "2027-01-15"},
	"aff9865dae2b973da9db685bf5fb88f764a7b3bdcaf45678c106fba293893f6e": {Doc: "aa679a087766", Block: 13, Expires: "2027-01-15"},
	"782a0555b677f81407c1c4b8d0aa119a92a1c1fcd5c1268d970f2ed574831bb4": {Doc: "aa679a087766", Block: 14, Expires: "2027-01-15"},
	"00d0a97f0b536e9b645bc5f685eafc7d43353b4207c07c39bb81bd3a84443f35": {Doc: "3af1793872a8", Block: 1, Expires: "2027-01-15"},
	"da4061efcabe60ef4e7992fa00246e9bb7a0d0d2eebcfe84804becdf7e902188": {Doc: "3af1793872a8", Block: 2, Expires: "2027-01-15"},
	"f1be4bd84766208c6dab9da424e0c70e3896c06129e4a2587d17d267f693a53a": {Doc: "3af1793872a8", Block: 3, Expires: "2027-01-15"},
	"291d371769a06e937c975620092c1f7618bf14e1cb330b5bf9cb89c783ae36c7": {Doc: "3af1793872a8", Block: 4, Expires: "2027-01-15"},
	"6f7045d2148bf07b6342d2738c17d3ae7e4904b81899f70d0148eab8465d26ad": {Doc: "3af1793872a8", Block: 5, Expires: "2027-01-15"},
	"90ca9a922883dede75878fab2cbc0365061651d67d6ee1de27f1301828a9dcb4": {Doc: "3af1793872a8", Block: 6, Expires: "2027-01-15"},
	"ef1e7d0fc4d784ffb40ba083e2b38db10f645af36972f8f6de65e8a81385f1cf": {Doc: "3af1793872a8", Block: 7, Expires: "2027-01-15"},
	"e190719570c2e785bcf05ea47123fd675d160c1179821acf4f341d8b5c0751bf": {Doc: "3af1793872a8", Block: 8, Expires: "2027-01-15"},
	"132d1bfc4bb2e067fc54c65849446e778af8739be4382dd4c3198ff1e879059a": {Doc: "3af1793872a8", Block: 9, Expires: "2027-01-15"},
	"dc15ad638e897d9495ee50b529736d4fbf90e0edf6d240c5006714c67510d3a3": {Doc: "3af1793872a8", Block: 10, Expires: "2027-01-15"},
	"7ea725c221189134a7c2939bf899377d879be7d24cde57f91a0a37b8fbef1b13": {Doc: "3af1793872a8", Block: 11, Expires: "2027-01-15"},
	"5160327f3f090055ee53f91810d506bb21ede6147890bff61cf8e3903e1bd9a2": {Doc: "3af1793872a8", Block: 12, Expires: "2027-01-15"},
	"bf292727d33ad78735758d3aa860ca8a9e0aa3003dc219cb52c91e3c339480aa": {Doc: "3af1793872a8", Block: 13, Expires: "2027-01-15"},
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
