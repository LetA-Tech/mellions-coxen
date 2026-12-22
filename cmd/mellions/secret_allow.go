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
	"56e6f915e44851e4150c871d8492ad20fef94a536192884a2d11c2c7caf2d7cf": {Doc: "cd162c1a2e0f", Block: 1, Expires: "2027-01-15"},
	"639518bf61b2a844d6413cce004d46f9b2418d07ab1eac41927473c0580bf3f1": {Doc: "cd162c1a2e0f", Block: 2, Expires: "2027-01-15"},
	"50ed0a29efc27ad8ba429da8a33fd41e38c66240ebda1d04416b9244522ad9ae": {Doc: "cd162c1a2e0f", Block: 3, Expires: "2027-01-15"},
	"5c682b48a49b3a1a2d7b3004bd2626be2f426b0963a39a99d09803a40dc9944c": {Doc: "cd162c1a2e0f", Block: 4, Expires: "2027-01-15"},
	"05758d9c6fc5ee624a0c1d002f38dc8253ce573416c07ed2c0db5124ffff34c2": {Doc: "cd162c1a2e0f", Block: 5, Expires: "2027-01-15"},
	"8fc1eee09ba8df82772c515caa812056c5c4eea473c359da2036239011d2a7e2": {Doc: "cd162c1a2e0f", Block: 6, Expires: "2027-01-15"},
	"808bb78a89e36bb76bebf72185a5bd6b57478fe19b5578c7c3756484daa889f4": {Doc: "cd162c1a2e0f", Block: 7, Expires: "2027-01-15"},
	"c9e74ca9c95eb36374848f9b38434e490a2375c7414945590de31ee86bb166a8": {Doc: "cd162c1a2e0f", Block: 8, Expires: "2027-01-15"},
	"668bf020f2c9e0154fadfa91a1a5adf27494e4138c3e6078c8bfcedd3cb806bf": {Doc: "3d0d3083c307", Block: 1, Expires: "2027-01-15"},
	"618233eb0b014bb71debe1fdeacde963da6121836ba77cc53e057926c021c88c": {Doc: "3d0d3083c307", Block: 2, Expires: "2027-01-15"},
	"53c8c8251d7faddd9fa79379563685e3a877f77106a96eadffb3174d705d7fb5": {Doc: "3d0d3083c307", Block: 3, Expires: "2027-01-15"},
	"44c4dbbf8ac1b1ab4d496b878cac284b5f4a1c6d21caf0b4adab4a6a71118580": {Doc: "3d0d3083c307", Block: 4, Expires: "2027-01-15"},
	"ca3b246dadd46864bee928e7842f47a50aa44f655b98a8431f56edd34855eca9": {Doc: "bff2ffb3f20a", Block: 1, Expires: "2027-01-15"},
	"d520923a476805ba26afd12995de91f3af86578d80ad981ca9ee94783c7afdc3": {Doc: "bff2ffb3f20a", Block: 2, Expires: "2027-01-15"},
	"40848e6a17bd2943050f92a91c7b24536e53bf262d47599a8437c5b12275052a": {Doc: "bff2ffb3f20a", Block: 3, Expires: "2027-01-15"},
	"6c86e5a553419b4dce4ba76feb12addb9ecfeba22f624e8bfe62465757874d29": {Doc: "bff2ffb3f20a", Block: 4, Expires: "2027-01-15"},
	"c6515115a841f448d2ec94a4d22101effbc9347b2c36a66a6c0bc658d25899b4": {Doc: "bff2ffb3f20a", Block: 5, Expires: "2027-01-15"},
	"b3f68339b5d29d6e79c5f3740578a8c311907f5f1a1632f1cf952eb479e25ea0": {Doc: "bff2ffb3f20a", Block: 6, Expires: "2027-01-15"},
	"ae304dbbf6c856e718465b64cbb95bc3bb402a589b24cd0a94e8cf67be0c405e": {Doc: "bff2ffb3f20a", Block: 7, Expires: "2027-01-15"},
	"69ce53145dbcfb70f62867d313ffa3abeb8cd87e073ba135e26157435f542acd": {Doc: "bff2ffb3f20a", Block: 8, Expires: "2027-01-15"},
	"db7f15dee029c33647275222458f7b57dec96e618d983d0dc8d0f8659fd32581": {Doc: "bff2ffb3f20a", Block: 9, Expires: "2027-01-15"},
	"abbf40ce9b86489226bf6ed6ee334624dc8ab049509530451b5be5239904a849": {Doc: "bff2ffb3f20a", Block: 10, Expires: "2027-01-15"},
	"56213293150b0e43f02f0dd9ddc87de965291d7df97ee9ce2c775b2a72f49a0e": {Doc: "bff2ffb3f20a", Block: 11, Expires: "2027-01-15"},
	"49a413c95b1c2fe6a8f1c7423f45cf8b922050af28edf4ed6ff159571e748edb": {Doc: "bff2ffb3f20a", Block: 12, Expires: "2027-01-15"},
	"aff9865dae2b973da9db685bf5fb88f764a7b3bdcaf45678c106fba293893f6e": {Doc: "bff2ffb3f20a", Block: 13, Expires: "2027-01-15"},
	"782a0555b677f81407c1c4b8d0aa119a92a1c1fcd5c1268d970f2ed574831bb4": {Doc: "bff2ffb3f20a", Block: 14, Expires: "2027-01-15"},
	"cd61a07efae60e629ad0922634306054b310f21fd3b02d3ab5b7ad736ee82c28": {Doc: "cb8a13116902", Block: 1, Expires: "2027-01-15"},
	"da4061efcabe60ef4e7992fa00246e9bb7a0d0d2eebcfe84804becdf7e902188": {Doc: "cb8a13116902", Block: 2, Expires: "2027-01-15"},
	"d09957e04b5e573c71609d1eeb8776b78ef89ef7f3682f42bada700ba76e04d0": {Doc: "cb8a13116902", Block: 3, Expires: "2027-01-15"},
	"ea2bde1bad8446db948e17523c069b51e4655471d485b06d0bda64fd5296df15": {Doc: "cb8a13116902", Block: 4, Expires: "2027-01-15"},
	"6f7045d2148bf07b6342d2738c17d3ae7e4904b81899f70d0148eab8465d26ad": {Doc: "cb8a13116902", Block: 5, Expires: "2027-01-15"},
	"1adb8d8de0011140c2aced54cac7d652ac8154e24a17349011af5e3f3c1394bc": {Doc: "cb8a13116902", Block: 6, Expires: "2027-01-15"},
	"ef1e7d0fc4d784ffb40ba083e2b38db10f645af36972f8f6de65e8a81385f1cf": {Doc: "cb8a13116902", Block: 7, Expires: "2027-01-15"},
	"e190719570c2e785bcf05ea47123fd675d160c1179821acf4f341d8b5c0751bf": {Doc: "cb8a13116902", Block: 8, Expires: "2027-01-15"},
	"d49ee2635817cd7e2b666ec07f3d1989da6af25a0cfc23167ce87e5fc9ad52e4": {Doc: "cb8a13116902", Block: 9, Expires: "2027-01-15"},
	"dc15ad638e897d9495ee50b529736d4fbf90e0edf6d240c5006714c67510d3a3": {Doc: "cb8a13116902", Block: 10, Expires: "2027-01-15"},
	"7ea725c221189134a7c2939bf899377d879be7d24cde57f91a0a37b8fbef1b13": {Doc: "cb8a13116902", Block: 11, Expires: "2027-01-15"},
	"5160327f3f090055ee53f91810d506bb21ede6147890bff61cf8e3903e1bd9a2": {Doc: "cb8a13116902", Block: 12, Expires: "2027-01-15"},
	"bf292727d33ad78735758d3aa860ca8a9e0aa3003dc219cb52c91e3c339480aa": {Doc: "cb8a13116902", Block: 13, Expires: "2027-01-15"},
	"17bede459fdf27008f6602650e060b67f3ab0eaff77ef6d73ce0215043ca4fef": {Doc: "03ee902036aa", Block: 1, Expires: "2027-01-15"},
	"92d705ababb2ed5980af7b8c39d13274aa3a527ce2cfb80c2b048aae61130597": {Doc: "03ee902036aa", Block: 2, Expires: "2027-01-15"},
	"bbf1a4cc0cb8c9325acc722b48512631987145878fe6e80e06a6cb6c8d11bb38": {Doc: "03ee902036aa", Block: 3, Expires: "2027-01-15"},
	"05fcff2933bc218b1655a3b7444a7e15aae1b45ec6921d26b20432c8c303d12c": {Doc: "03ee902036aa", Block: 4, Expires: "2027-01-15"},
	"838e0a094debc0d57c789350e1f8123f2e4ec6980da68ce9b19de8436fbce869": {Doc: "03ee902036aa", Block: 5, Expires: "2027-01-15"},
	"310562f1c5de0d40bc70b6e24d2b7e638c9a633629744859b6f0c292b2d5588c": {Doc: "03ee902036aa", Block: 6, Expires: "2027-01-15"},
	"9cd231633a7b0acb957702b4d493f93e77bfa18b17365118b819af2f19079a89": {Doc: "03ee902036aa", Block: 7, Expires: "2027-01-15"},
	"a4af47c62f8aaff3e9709a8beed8b5427ec274e193071bc0ae90df9bf690944c": {Doc: "03ee902036aa", Block: 8, Expires: "2027-01-15"},
	"45306fb45c61264f0643b834d5cddc5837a8fbb399e15b00533132a049217852": {Doc: "03ee902036aa", Block: 9, Expires: "2027-01-15"},
	"c4050c4da03680de7c40c3db7e0da13e3ef72ea8920adf5565d971fe428015d1": {Doc: "03ee902036aa", Block: 10, Expires: "2027-01-15"},
	"45bf436ac5419193d0c759cb438a830a5f46108e4be1a6bce95f74f945806671": {Doc: "03ee902036aa", Block: 11, Expires: "2027-01-15"},
	"7d7ce5debd50c6122a2604192be6929678f1dbadc7533bfdce6b6b5cd05a95a1": {Doc: "03ee902036aa", Block: 12, Expires: "2027-01-15"},
	"62df2f5baccedf09237959bfa233bb0eeb0b2b77f69327420cc12c852b1712d5": {Doc: "03ee902036aa", Block: 13, Expires: "2027-01-15"},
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
