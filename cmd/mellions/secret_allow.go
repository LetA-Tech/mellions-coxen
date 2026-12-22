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
	"56e6f915e44851e4150c871d8492ad20fef94a536192884a2d11c2c7caf2d7cf": {Doc: "dda1bab3b54e", Block: 1, Expires: "2027-01-15"},
	"99de3fc0c4443bc603f1dbd8da01672d0f43618cfe64ecf14481732f9fa16f17": {Doc: "dda1bab3b54e", Block: 2, Expires: "2027-01-15"},
	"00d911b52b108b49396ad3d1ab68ff91772f81c0147bb87b0a44fbf7ee542e05": {Doc: "dda1bab3b54e", Block: 3, Expires: "2027-01-15"},
	"5c682b48a49b3a1a2d7b3004bd2626be2f426b0963a39a99d09803a40dc9944c": {Doc: "dda1bab3b54e", Block: 4, Expires: "2027-01-15"},
	"05758d9c6fc5ee624a0c1d002f38dc8253ce573416c07ed2c0db5124ffff34c2": {Doc: "dda1bab3b54e", Block: 5, Expires: "2027-01-15"},
	"8fc1eee09ba8df82772c515caa812056c5c4eea473c359da2036239011d2a7e2": {Doc: "dda1bab3b54e", Block: 6, Expires: "2027-01-15"},
	"808bb78a89e36bb76bebf72185a5bd6b57478fe19b5578c7c3756484daa889f4": {Doc: "dda1bab3b54e", Block: 7, Expires: "2027-01-15"},
	"c9e74ca9c95eb36374848f9b38434e490a2375c7414945590de31ee86bb166a8": {Doc: "dda1bab3b54e", Block: 8, Expires: "2027-01-15"},
	"a90639502c649a59bc6810c30205fbca3aa53c358a1c84ff86419a81e80d995a": {Doc: "7f05b2b5eaf7", Block: 1, Expires: "2027-01-15"},
	"618233eb0b014bb71debe1fdeacde963da6121836ba77cc53e057926c021c88c": {Doc: "7f05b2b5eaf7", Block: 2, Expires: "2027-01-15"},
	"53c8c8251d7faddd9fa79379563685e3a877f77106a96eadffb3174d705d7fb5": {Doc: "7f05b2b5eaf7", Block: 3, Expires: "2027-01-15"},
	"44c4dbbf8ac1b1ab4d496b878cac284b5f4a1c6d21caf0b4adab4a6a71118580": {Doc: "7f05b2b5eaf7", Block: 4, Expires: "2027-01-15"},
	"ca3b246dadd46864bee928e7842f47a50aa44f655b98a8431f56edd34855eca9": {Doc: "7836e24e4ada", Block: 1, Expires: "2027-01-15"},
	"8f58b74e2260e5d2d39f2c6938b1f3f03ed11d6ad81e472d6536913b9e1e1c97": {Doc: "7836e24e4ada", Block: 2, Expires: "2027-01-15"},
	"b6c1e4ad6f3c9a2c1c7c34c41d2c6ff137d7a0e48319dbd504a6ea3217cc257b": {Doc: "7836e24e4ada", Block: 3, Expires: "2027-01-15"},
	"b8410c62f13b34231ba3ad1167acc5644c614f75d46806328a179353aa39cf55": {Doc: "7836e24e4ada", Block: 4, Expires: "2027-01-15"},
	"c6515115a841f448d2ec94a4d22101effbc9347b2c36a66a6c0bc658d25899b4": {Doc: "7836e24e4ada", Block: 5, Expires: "2027-01-15"},
	"b3f68339b5d29d6e79c5f3740578a8c311907f5f1a1632f1cf952eb479e25ea0": {Doc: "7836e24e4ada", Block: 6, Expires: "2027-01-15"},
	"2795f530172d7480e043fa2905c86da1d42a974ca54ec66dd3cea36d743ee86a": {Doc: "7836e24e4ada", Block: 7, Expires: "2027-01-15"},
	"9e2bcfd9bf1184fe40e6eae8415dd44d14af86e78804dcadea769acac4ef543e": {Doc: "7836e24e4ada", Block: 8, Expires: "2027-01-15"},
	"2316e17219d57e08280cc4c6942a92c0f48036ffb9afbe43bdc72c3808675770": {Doc: "7836e24e4ada", Block: 9, Expires: "2027-01-15"},
	"08825425b9ec338b727868e40d8c4bf26a897bfc55d4d69a6680f05d469de61a": {Doc: "7836e24e4ada", Block: 10, Expires: "2027-01-15"},
	"12700d2401d09dba0e805f809e66f792188f0599664f8b0d3930ece419018d26": {Doc: "7836e24e4ada", Block: 11, Expires: "2027-01-15"},
	"61a3ba07c8271ec9f478f3ba4468065bae48a5b06f74812d2147331eff444842": {Doc: "7836e24e4ada", Block: 12, Expires: "2027-01-15"},
	"2c45fc3dc9199e7bfcdb893f6ec2794cc5329bbd8f3918ea9d637b06d02a8a1f": {Doc: "7836e24e4ada", Block: 13, Expires: "2027-01-15"},
	"782a0555b677f81407c1c4b8d0aa119a92a1c1fcd5c1268d970f2ed574831bb4": {Doc: "7836e24e4ada", Block: 14, Expires: "2027-01-15"},
	"cd61a07efae60e629ad0922634306054b310f21fd3b02d3ab5b7ad736ee82c28": {Doc: "9ae1ca8ded6e", Block: 1, Expires: "2027-01-15"},
	"c59cecba7c9daf4138b649255948fdf7471242511384298cc35e4bc121f8b088": {Doc: "9ae1ca8ded6e", Block: 2, Expires: "2027-01-15"},
	"6b8d9a96fcec34ea1da45d26435122015a4e7ea6ba3d6340aa673a6fd0304246": {Doc: "9ae1ca8ded6e", Block: 3, Expires: "2027-01-15"},
	"13069b6c96ab9abf8adf0b53863e59e8ba61501cb55f836849c28c9d72d88c9f": {Doc: "9ae1ca8ded6e", Block: 4, Expires: "2027-01-15"},
	"6f7045d2148bf07b6342d2738c17d3ae7e4904b81899f70d0148eab8465d26ad": {Doc: "9ae1ca8ded6e", Block: 5, Expires: "2027-01-15"},
	"1adb8d8de0011140c2aced54cac7d652ac8154e24a17349011af5e3f3c1394bc": {Doc: "9ae1ca8ded6e", Block: 6, Expires: "2027-01-15"},
	"42636819731d4bad68e87df70ea275f08ead6b078852c21b6b0a8dc5bb646551": {Doc: "9ae1ca8ded6e", Block: 7, Expires: "2027-01-15"},
	"c887eb02c12160aa57c61b9a02abb96334a5b191d2768066f6f4ae29fdb18337": {Doc: "9ae1ca8ded6e", Block: 8, Expires: "2027-01-15"},
	"e1a3479a3d827c4c8a6bc77edf7d919ca1db4f01cea519d229d3890351cd43c3": {Doc: "9ae1ca8ded6e", Block: 9, Expires: "2027-01-15"},
	"9c7fb0f16ef9db2f925e06ed50b57b93fb320e85f8d52fe49b33616e5c2d6239": {Doc: "9ae1ca8ded6e", Block: 10, Expires: "2027-01-15"},
	"2fb15ec0fcc93f9d95a8a283b40efe03207789d9c87710085fa3663d075ccb35": {Doc: "9ae1ca8ded6e", Block: 11, Expires: "2027-01-15"},
	"acf649f684a6ac5593d2665abac6fa41a68213bce1a21913eb6a67e43afc1a81": {Doc: "9ae1ca8ded6e", Block: 12, Expires: "2027-01-15"},
	"bf292727d33ad78735758d3aa860ca8a9e0aa3003dc219cb52c91e3c339480aa": {Doc: "9ae1ca8ded6e", Block: 13, Expires: "2027-01-15"},
	"17bede459fdf27008f6602650e060b67f3ab0eaff77ef6d73ce0215043ca4fef": {Doc: "3d2e8ef30e88", Block: 1, Expires: "2027-01-15"},
	"bc78f897937cae55ce42786cab9251e9161d8051664af4656025a9473a6c9c60": {Doc: "3d2e8ef30e88", Block: 2, Expires: "2027-01-15"},
	"94df5dbe65fd34d10324f2608f8530e4a5be745e4b736666689ec8b008278198": {Doc: "3d2e8ef30e88", Block: 3, Expires: "2027-01-15"},
	"d284b42cbe99081c67e4b93adf9809e9815b5f0b8457d159b6645b5bb4b759f9": {Doc: "3d2e8ef30e88", Block: 4, Expires: "2027-01-15"},
	"838e0a094debc0d57c789350e1f8123f2e4ec6980da68ce9b19de8436fbce869": {Doc: "3d2e8ef30e88", Block: 5, Expires: "2027-01-15"},
	"310562f1c5de0d40bc70b6e24d2b7e638c9a633629744859b6f0c292b2d5588c": {Doc: "3d2e8ef30e88", Block: 6, Expires: "2027-01-15"},
	"cc55c22d90dd4378edec26715da2c7a84b2c1cacd183b80d587244d5b1933fb0": {Doc: "3d2e8ef30e88", Block: 7, Expires: "2027-01-15"},
	"91937263299b909355dfe780807a93d737bccbf1e846e863beb832965558aea0": {Doc: "3d2e8ef30e88", Block: 8, Expires: "2027-01-15"},
	"18f9ceb0bb1fb2403da0142e3abfdd232fe9ccdde3e7da7ab3efb6b565003e2e": {Doc: "3d2e8ef30e88", Block: 9, Expires: "2027-01-15"},
	"23ffdabd95a66de508669fb829613ce20ee327bf25f5796cfda60975d81b73f3": {Doc: "3d2e8ef30e88", Block: 10, Expires: "2027-01-15"},
	"df5cba95b76e8f48ea43c30fefad88aece8e198e7c52af4b54f2c6cdd4b9372a": {Doc: "3d2e8ef30e88", Block: 11, Expires: "2027-01-15"},
	"6cb826e67c73eb65945eec7f7c41faa44365197ad011306c2a020b6b960e1fc3": {Doc: "3d2e8ef30e88", Block: 12, Expires: "2027-01-15"},
	"62df2f5baccedf09237959bfa233bb0eeb0b2b77f69327420cc12c852b1712d5": {Doc: "3d2e8ef30e88", Block: 13, Expires: "2027-01-15"},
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
