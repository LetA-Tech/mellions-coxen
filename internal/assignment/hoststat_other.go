// Mellions Engineer
// Built and maintained by LetA Tech Ltd.
// Contact: leta@letatech.ca

//go:build !unix

package assignment

import "os"

// deviceOf says nothing where the platform has no device number to compare.
func deviceOf(os.FileInfo) (uint64, bool) { return 0, false }

// ownerOf says nothing where the platform has no owner to read.
func ownerOf(os.FileInfo) (int, bool) { return 0, false }
