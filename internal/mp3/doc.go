// Package mp3 inspects MP3 files by walking their frame headers, without
// decoding audio.
//
// Layout of a .mp3 file:
//
//	+----------------------+  optional, at the start
//	| ID3v2 tag            |  "ID3" ver(2) flags(1) size(4, syncsafe: 7 bits/byte)
//	|   frames: TIT2, ...  |  size excludes this 10-byte header (+10 more if a
//	+----------------------+  footer is flagged)
//	| MPEG audio frame     |  4-byte header, optional 2-byte CRC, then audio
//	| MPEG audio frame     |  data; frames sit back to back with no index, so
//	| ...                  |  each header is the only way to find the next one
//	+----------------------+
//	| ID3v1 tag            |  optional, last 128 bytes, starts with "TAG"
//	+----------------------+
//
// Frame header, 32 bits (ISO/IEC 11172-3 and 13818-3):
//
//	AAAAAAAA AAABBCCD EEEEFFGH IIJJKLMM
//
//	A  11  frame sync, all ones
//	B   2  version: 00 MPEG-2.5, 01 reserved, 10 MPEG-2, 11 MPEG-1
//	C   2  layer: 01 Layer III, 10 Layer II, 11 Layer I
//	D   1  protection: 0 means a 16-bit CRC follows the header
//	E   4  bitrate index (table depends on version and layer; 0 free, 15 bad)
//	F   2  sample rate index (44100/48000/32000 Hz for MPEG-1, halved for
//	       MPEG-2, quartered for MPEG-2.5; 11 reserved)
//	G   1  padding: the frame carries one extra byte
//	H   1  private
//	I   2  channel mode
//	J   2  mode extension
//	K   1  copyright
//	L   1  original
//	M   2  emphasis
//
// A Layer III frame holds 1152 samples in MPEG-1 and 576 in MPEG-2 and 2.5, and
// is samples/8 * bitrate / sampleRate + padding bytes long. A file's duration is
// the sum of its frames' samples over the sample rate.
package mp3
