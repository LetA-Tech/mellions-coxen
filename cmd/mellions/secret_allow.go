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
	"4bf35950c1d4c750232fdcd3669aec83f86f50be9c118352819be06513300c33": {Doc: "e3c438b08209", Block: 1, Expires: "2027-01-15"},
	"639518bf61b2a844d6413cce004d46f9b2418d07ab1eac41927473c0580bf3f1": {Doc: "e3c438b08209", Block: 2, Expires: "2027-01-15"},
	"4ba525a9ad49c8175a8b33aeab66514e4c5756c84b4b4d8ad80dbc9f9a2fc2a0": {Doc: "e3c438b08209", Block: 3, Expires: "2027-01-15"},
	"70eba7969c61aa4b6ea890283d3bc63a256d2b04342dcb81c414a8391f32bf17": {Doc: "e3c438b08209", Block: 4, Expires: "2027-01-15"},
	"530b6b991b333a3e458dd974ccb4c056eb65359c9f0c8291c19f89103836ad78": {Doc: "e3c438b08209", Block: 5, Expires: "2027-01-15"},
	"8fc1eee09ba8df82772c515caa812056c5c4eea473c359da2036239011d2a7e2": {Doc: "e3c438b08209", Block: 6, Expires: "2027-01-15"},
	"fa5eff2ea330e10862db08751b2084a711d996c1cfd058840276ac8c3575e6da": {Doc: "e3c438b08209", Block: 7, Expires: "2027-01-15"},
	"c9e74ca9c95eb36374848f9b38434e490a2375c7414945590de31ee86bb166a8": {Doc: "e3c438b08209", Block: 8, Expires: "2027-01-15"},
	"63a7470ad70c5510277fae007ae8eeaf1935977805cc86b1fcb4905e5a5ab9df": {Doc: "fa7f9440aef0", Block: 1, Expires: "2027-01-15"},
	"60eba6fd9825f57e1b6fcc58eeb2be717313057ccc1fc8b7bcddbd04a98af88d": {Doc: "fa7f9440aef0", Block: 2, Expires: "2027-01-15"},
	"53c8c8251d7faddd9fa79379563685e3a877f77106a96eadffb3174d705d7fb5": {Doc: "fa7f9440aef0", Block: 3, Expires: "2027-01-15"},
	"54fa20afa08c631e54e6c3530986c4fc1e20574b0778218203c2da0b269e5b6c": {Doc: "fa7f9440aef0", Block: 4, Expires: "2027-01-15"},
	"d63e201f5d80d0ca47b119f5910c6bb0ceb60807520415f046d11cc36704e169": {Doc: "2a4c313c36f6", Block: 1, Expires: "2027-01-15"},
	"d520923a476805ba26afd12995de91f3af86578d80ad981ca9ee94783c7afdc3": {Doc: "2a4c313c36f6", Block: 2, Expires: "2027-01-15"},
	"577aa5a2cc8ef9642eb6a2fe43711309301446dc965a51c5f90553c9a6b8f8e3": {Doc: "2a4c313c36f6", Block: 3, Expires: "2027-01-15"},
	"499c53090ed8d45440d0f140598f32dabe0807e55fbe1d49a1a53bf3fbe174a0": {Doc: "2a4c313c36f6", Block: 4, Expires: "2027-01-15"},
	"c6515115a841f448d2ec94a4d22101effbc9347b2c36a66a6c0bc658d25899b4": {Doc: "2a4c313c36f6", Block: 5, Expires: "2027-01-15"},
	"84e4819f6e393eaade57235935b48cee77b06eaf7c2233a6b3c685e75c3e18de": {Doc: "2a4c313c36f6", Block: 6, Expires: "2027-01-15"},
	"facdb6707975532c6f98ad13978f4572ff7e2eb14d374ff01b2e40de8d9ba9b1": {Doc: "2a4c313c36f6", Block: 7, Expires: "2027-01-15"},
	"15c5f01c313b2d67c88d94ba8409bea7efe05841668a2f0e7c773ec76822c174": {Doc: "2a4c313c36f6", Block: 8, Expires: "2027-01-15"},
	"dbf66b474c7e56093c76a63b7ef25196fe3b98aa598b985c801a0a81329eeafb": {Doc: "2a4c313c36f6", Block: 9, Expires: "2027-01-15"},
	"de77bd1f96428c2779e4ac4ce51b27470fe2e1c47b76c3e99b4756daacbf0ded": {Doc: "2a4c313c36f6", Block: 10, Expires: "2027-01-15"},
	"325638920f5f1c0f1b466467f1afa752df5443a3694684f139244c5de39a7fa9": {Doc: "2a4c313c36f6", Block: 11, Expires: "2027-01-15"},
	"0e3d4ef03e18b36bf0c712af2009cadc460c767ea2919fc97ff9389d98f8d69a": {Doc: "2a4c313c36f6", Block: 12, Expires: "2027-01-15"},
	"235459ebd8d2bf32808b475ac4ab00078aa366b7d12d7878cfbf3581c419d2dc": {Doc: "2a4c313c36f6", Block: 13, Expires: "2027-01-15"},
	"782a0555b677f81407c1c4b8d0aa119a92a1c1fcd5c1268d970f2ed574831bb4": {Doc: "2a4c313c36f6", Block: 14, Expires: "2027-01-15"},
	"2ed69277d77b0dbb02bef21d16d0c8d8bf2c23b99f16767117574e71582605db": {Doc: "a23c97c7bb6e", Block: 1, Expires: "2027-01-15"},
	"da4061efcabe60ef4e7992fa00246e9bb7a0d0d2eebcfe84804becdf7e902188": {Doc: "a23c97c7bb6e", Block: 2, Expires: "2027-01-15"},
	"eae9a16a3667006e68e5e1fd91007f84911e922b9e8fd08a200780a76e4f511f": {Doc: "a23c97c7bb6e", Block: 3, Expires: "2027-01-15"},
	"fa18e8c118cfd05b2ec1e6456f997b48d8dbcc7ddd159781a4621624c9870264": {Doc: "a23c97c7bb6e", Block: 4, Expires: "2027-01-15"},
	"6f7045d2148bf07b6342d2738c17d3ae7e4904b81899f70d0148eab8465d26ad": {Doc: "a23c97c7bb6e", Block: 5, Expires: "2027-01-15"},
	"90ca9a922883dede75878fab2cbc0365061651d67d6ee1de27f1301828a9dcb4": {Doc: "a23c97c7bb6e", Block: 6, Expires: "2027-01-15"},
	"f70d93c56b156e7a3834174d4a1201da63adb7fb0e6010fbd454125ead5ddd24": {Doc: "a23c97c7bb6e", Block: 7, Expires: "2027-01-15"},
	"29e1f3b91a73ca9f25a49d07ad9ccf0367904968709b2002db13ea7e75012251": {Doc: "a23c97c7bb6e", Block: 8, Expires: "2027-01-15"},
	"3f94b1d3242fe662f11e1ccc865124d5e19bdd9dca6c0adf471606d0f0bcbee5": {Doc: "a23c97c7bb6e", Block: 9, Expires: "2027-01-15"},
	"c1f77daafcb3907a291c09851f5a3440182deb0760bd61e492bea10bd759ea9d": {Doc: "a23c97c7bb6e", Block: 10, Expires: "2027-01-15"},
	"25dfe7e0b6b7d425c3525d28ebc80e3bd180ca1d3d5761555bce5b55509d8684": {Doc: "a23c97c7bb6e", Block: 11, Expires: "2027-01-15"},
	"43b660b854b53ca5594d38c961b706b0c4a99d0bd94c429828a291b02a973e2a": {Doc: "a23c97c7bb6e", Block: 12, Expires: "2027-01-15"},
	"bf292727d33ad78735758d3aa860ca8a9e0aa3003dc219cb52c91e3c339480aa": {Doc: "a23c97c7bb6e", Block: 13, Expires: "2027-01-15"},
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
