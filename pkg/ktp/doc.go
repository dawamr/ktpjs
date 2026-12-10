// Package ktp defines the public result contract of the KTP OCR engine:
// field names, field statuses, validation warnings and the Result type with
// its JSON marshalling.
//
// The contract is deliberately neutral. Nothing in this package returns,
// implies or accepts a verdict, a verification or an approval: a Result only
// carries extracted values, per-field confidence, structural warnings and the
// constant meta.verification value "unverified".
//
// Raw text and normalized values are never altered by marshalling; callers may
// always see exactly what recognition produced.
package ktp
