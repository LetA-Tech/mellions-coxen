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
	"d25630f1ed64ee6dee10a4e8a959afc6186d34e8c979205e30c3eca8f6f83612": {Doc: "1bf5bd4a4c38", Block: 1, Expires: "2027-01-15"},
	"9819f8e4f4f3229dff36f6537af898c6cc1e76264243487c6adcb17caf85d110": {Doc: "1bf5bd4a4c38", Block: 2, Expires: "2027-01-15"},
	"986c78ed18f9ecc2b952d30a40b6ca6f88c328d9d0568c4ae0b15cb64e6b5386": {Doc: "1bf5bd4a4c38", Block: 3, Expires: "2027-01-15"},
	"94b41ae12681f4504179f8ae51787369bcbf97c88ee52acc9f887466c78f4ff9": {Doc: "1bf5bd4a4c38", Block: 4, Expires: "2027-01-15"},
	"818d1f2dedffc7e861b9504a9ef6dfea7fee6748deda6cadeeee6e08e820334b": {Doc: "1bf5bd4a4c38", Block: 5, Expires: "2027-01-15"},
	"089c4a71a7fbfaf50cfada0d5ad133c8153f90005451a02ed9e564eb9a775617": {Doc: "1bf5bd4a4c38", Block: 6, Expires: "2027-01-15"},
	"2017ee68b348524599ea97e886835c94d81b53fd5bdaf6a217b08c16a3d042a1": {Doc: "1bf5bd4a4c38", Block: 7, Expires: "2027-01-15"},
	"b53ee2196e52cd17e7bb12ddbf67fc1b475fd8289747a4b04fdad9c263413e1c": {Doc: "1bf5bd4a4c38", Block: 8, Expires: "2027-01-15"},
	"72e7309f20f3fafa30985a721840f35dc72496518ac87c444524fbefd92efd1b": {Doc: "6e25a46bcaec", Block: 1, Expires: "2027-01-15"},
	"7f3b03e517943e66f9cd8fb0d97f940968c4bc47d0277c225c4b0ac72f05aa16": {Doc: "6e25a46bcaec", Block: 2, Expires: "2027-01-15"},
	"f6682c48508a9ec041f78f89df42ac08276da54883a49f51ce0ed58b000a8537": {Doc: "6e25a46bcaec", Block: 3, Expires: "2027-01-15"},
	"36dc2faef1f8d5dc5b3c5c2cbba717fefa1c4d77dd20a24de4c58041cfa466c0": {Doc: "6e25a46bcaec", Block: 4, Expires: "2027-01-15"},
	"80bc6c1980cc2e1017c3dac03563dc668b43f0604f6462934247b81d73ada279": {Doc: "6e25a46bcaec", Block: 5, Expires: "2027-01-15"},
	"fca05bc0b8809b340d3c695f6af7e5778f2ba42147f47cac4771ae3f7a7e6fce": {Doc: "6e25a46bcaec", Block: 6, Expires: "2027-01-15"},
	"9fe7d977ce372838fd4fc58a37648ab21e4467bbd99213a3459c716cf3d07ede": {Doc: "6e25a46bcaec", Block: 7, Expires: "2027-01-15"},
	"be9d0e6cef152e8f1db16bfc981ba9b085154a12ceb90519c41f188caf02a074": {Doc: "6e25a46bcaec", Block: 8, Expires: "2027-01-15"},
	"712cff366525d78e3b028b28660c733eb3efc09eb9348b29ab05ea480d05f82b": {Doc: "f47492010ca5", Block: 1, Expires: "2027-01-15"},
	"561daee764f0e9c8324adbb1c57b208e6f71984af93cf492265763dd74b81a4b": {Doc: "f47492010ca5", Block: 2, Expires: "2027-01-15"},
	"04bb341fe01eaa0f514f1ac046069d83d4b07f691c18096a4ccdcfe180063ccf": {Doc: "f47492010ca5", Block: 3, Expires: "2027-01-15"},
	"6b47ea7ef46bb98937356e32b9def1576ad02812715794fa2653efdaca33f996": {Doc: "f47492010ca5", Block: 4, Expires: "2027-01-15"},
	"54790244c23495ca8bc6e6ae342898d1a3635c8bbd505c7c41eaf6583eef0a6b": {Doc: "5bb5363bff03", Block: 1, Expires: "2027-01-15"},
	"c8c6d32f2a1eb9dcb54cd3dde0e35a2c00ef8366a196052e179085419e41ed2e": {Doc: "5bb5363bff03", Block: 2, Expires: "2027-01-15"},
	"c95ce795b061430439a68c4bb6f5de6aa915540f7ee44992e9973a3888686744": {Doc: "5bb5363bff03", Block: 3, Expires: "2027-01-15"},
	"8bc98688f37b8493bdccc4e726f3bac11dd969467d55dd6cf323f5c3f15858e2": {Doc: "5bb5363bff03", Block: 5, Expires: "2027-01-15"},
	"c02cb549801d5752ba45e6049eb5952128283ff70b5bc434edfad7d5d61a322f": {Doc: "5bb5363bff03", Block: 6, Expires: "2027-01-15"},
	"99a227e8e9b9cc0039e055d5981c15ff81a521702e97dc2bf383b165e2e5208e": {Doc: "5bb5363bff03", Block: 9, Expires: "2027-01-15"},
	"9793b364120119902dfca43543749ca441a5af06151decf1a85d4cf68bd42069": {Doc: "5bb5363bff03", Block: 10, Expires: "2027-01-15"},
	"93a9fc00f3ba9e3b33ceba85c4cc0a09b4d531b355ed3fd32d7560c2e3575b13": {Doc: "5bb5363bff03", Block: 11, Expires: "2027-01-15"},
	"ca3b246dadd46864bee928e7842f47a50aa44f655b98a8431f56edd34855eca9": {Doc: "6bb9b5e4671f", Block: 1, Expires: "2027-01-15"},
	"8f58b74e2260e5d2d39f2c6938b1f3f03ed11d6ad81e472d6536913b9e1e1c97": {Doc: "6bb9b5e4671f", Block: 2, Expires: "2027-01-15"},
	"4c36f8ff8d85eb92e4fc7fa2852b349f59ec67d62745b0cc497232b380ba108c": {Doc: "6bb9b5e4671f", Block: 3, Expires: "2027-01-15"},
	"b8410c62f13b34231ba3ad1167acc5644c614f75d46806328a179353aa39cf55": {Doc: "6bb9b5e4671f", Block: 4, Expires: "2027-01-15"},
	"c6515115a841f448d2ec94a4d22101effbc9347b2c36a66a6c0bc658d25899b4": {Doc: "6bb9b5e4671f", Block: 5, Expires: "2027-01-15"},
	"b3f68339b5d29d6e79c5f3740578a8c311907f5f1a1632f1cf952eb479e25ea0": {Doc: "6bb9b5e4671f", Block: 6, Expires: "2027-01-15"},
	"2795f530172d7480e043fa2905c86da1d42a974ca54ec66dd3cea36d743ee86a": {Doc: "6bb9b5e4671f", Block: 7, Expires: "2027-01-15"},
	"26ad2a21e999d647c43c64939459040eff134922697084faf49fa629c4f1431b": {Doc: "6bb9b5e4671f", Block: 8, Expires: "2027-01-15"},
	"2316e17219d57e08280cc4c6942a92c0f48036ffb9afbe43bdc72c3808675770": {Doc: "6bb9b5e4671f", Block: 9, Expires: "2027-01-15"},
	"e2e8e3d8cafe917c3257b37c7e37d837be4604a524d9e856d2296bc33aad85af": {Doc: "6bb9b5e4671f", Block: 10, Expires: "2027-01-15"},
	"12700d2401d09dba0e805f809e66f792188f0599664f8b0d3930ece419018d26": {Doc: "6bb9b5e4671f", Block: 11, Expires: "2027-01-15"},
	"61a3ba07c8271ec9f478f3ba4468065bae48a5b06f74812d2147331eff444842": {Doc: "6bb9b5e4671f", Block: 12, Expires: "2027-01-15"},
	"2c45fc3dc9199e7bfcdb893f6ec2794cc5329bbd8f3918ea9d637b06d02a8a1f": {Doc: "6bb9b5e4671f", Block: 13, Expires: "2027-01-15"},
	"7c1ddca82cb38ad3c91ee920db2b4b66ffff43847d4d1d34872ae719e44abbac": {Doc: "6bb9b5e4671f", Block: 14, Expires: "2027-01-15"},
	"cd61a07efae60e629ad0922634306054b310f21fd3b02d3ab5b7ad736ee82c28": {Doc: "1102eecc5ac5", Block: 1, Expires: "2027-01-15"},
	"c59cecba7c9daf4138b649255948fdf7471242511384298cc35e4bc121f8b088": {Doc: "1102eecc5ac5", Block: 2, Expires: "2027-01-15"},
	"c0e78fc197b12ab8ff0b90048ba1e8e5b2e7302aa75c8e8bb6d0ca3b9f8c6ea8": {Doc: "1102eecc5ac5", Block: 3, Expires: "2027-01-15"},
	"13069b6c96ab9abf8adf0b53863e59e8ba61501cb55f836849c28c9d72d88c9f": {Doc: "1102eecc5ac5", Block: 4, Expires: "2027-01-15"},
	"6f7045d2148bf07b6342d2738c17d3ae7e4904b81899f70d0148eab8465d26ad": {Doc: "1102eecc5ac5", Block: 5, Expires: "2027-01-15"},
	"1adb8d8de0011140c2aced54cac7d652ac8154e24a17349011af5e3f3c1394bc": {Doc: "1102eecc5ac5", Block: 6, Expires: "2027-01-15"},
	"42636819731d4bad68e87df70ea275f08ead6b078852c21b6b0a8dc5bb646551": {Doc: "1102eecc5ac5", Block: 7, Expires: "2027-01-15"},
	"87e9a81ae98f4be9cd5b2d29c79666d393f12e81b712c40f2ffc52b673d7db58": {Doc: "1102eecc5ac5", Block: 8, Expires: "2027-01-15"},
	"e1a3479a3d827c4c8a6bc77edf7d919ca1db4f01cea519d229d3890351cd43c3": {Doc: "1102eecc5ac5", Block: 9, Expires: "2027-01-15"},
	"a8299f63fd3aa7f1ccfd2652ae1639e60b4a6f9d7fbff86a662fe7a73d6a193d": {Doc: "1102eecc5ac5", Block: 10, Expires: "2027-01-15"},
	"2fb15ec0fcc93f9d95a8a283b40efe03207789d9c87710085fa3663d075ccb35": {Doc: "1102eecc5ac5", Block: 11, Expires: "2027-01-15"},
	"acf649f684a6ac5593d2665abac6fa41a68213bce1a21913eb6a67e43afc1a81": {Doc: "1102eecc5ac5", Block: 12, Expires: "2027-01-15"},
	"8894afe793451c2043397d5bc21c88bf358e17594ecce972b68ab7165d084083": {Doc: "1102eecc5ac5", Block: 13, Expires: "2027-01-15"},
	"17bede459fdf27008f6602650e060b67f3ab0eaff77ef6d73ce0215043ca4fef": {Doc: "4e01660135ad", Block: 1, Expires: "2027-01-15"},
	"bc78f897937cae55ce42786cab9251e9161d8051664af4656025a9473a6c9c60": {Doc: "4e01660135ad", Block: 2, Expires: "2027-01-15"},
	"7f58e4c41afbe2a94605f13475f8241e68cda38a72ad11ad25099ea42768854d": {Doc: "4e01660135ad", Block: 3, Expires: "2027-01-15"},
	"d284b42cbe99081c67e4b93adf9809e9815b5f0b8457d159b6645b5bb4b759f9": {Doc: "4e01660135ad", Block: 4, Expires: "2027-01-15"},
	"838e0a094debc0d57c789350e1f8123f2e4ec6980da68ce9b19de8436fbce869": {Doc: "4e01660135ad", Block: 5, Expires: "2027-01-15"},
	"310562f1c5de0d40bc70b6e24d2b7e638c9a633629744859b6f0c292b2d5588c": {Doc: "4e01660135ad", Block: 6, Expires: "2027-01-15"},
	"70c9852fc4dad265b8df96e13267510519e0045f69d90ace9fcdf2c43f5a9911": {Doc: "4e01660135ad", Block: 7, Expires: "2027-01-15"},
	"065856aafee21727aecbdb7ccb849f2f5827032d2de4376e5386259cd11638e8": {Doc: "4e01660135ad", Block: 8, Expires: "2027-01-15"},
	"18f9ceb0bb1fb2403da0142e3abfdd232fe9ccdde3e7da7ab3efb6b565003e2e": {Doc: "4e01660135ad", Block: 9, Expires: "2027-01-15"},
	"84137e5e4b4daf5bb37b25b4a6e36afabe80f37ad7b37ab94b6d1bbb64f340d3": {Doc: "4e01660135ad", Block: 10, Expires: "2027-01-15"},
	"df5cba95b76e8f48ea43c30fefad88aece8e198e7c52af4b54f2c6cdd4b9372a": {Doc: "4e01660135ad", Block: 11, Expires: "2027-01-15"},
	"6cb826e67c73eb65945eec7f7c41faa44365197ad011306c2a020b6b960e1fc3": {Doc: "4e01660135ad", Block: 12, Expires: "2027-01-15"},
	"bcfc1e0c96d84880abbd80a896aac39b24d954cde0a29c18f102392bec4d75bd": {Doc: "4e01660135ad", Block: 13, Expires: "2027-01-15"},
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
