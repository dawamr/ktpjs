package ktp

// FieldName identifies one data field of an Indonesian KTP. The string value
// is the JSON key used by the result contract (spec §6).
type FieldName string

// The KTP fields in scope. Their order is the canonical order of AllFields.
const (
	FieldNIK              FieldName = "nik"
	FieldNama             FieldName = "nama"
	FieldTempatLahir      FieldName = "tempatLahir"
	FieldTanggalLahir     FieldName = "tanggalLahir"
	FieldJenisKelamin     FieldName = "jenisKelamin"
	FieldAlamat           FieldName = "alamat"
	FieldRtRw             FieldName = "rtRw"
	FieldKelurahan        FieldName = "kelurahan"
	FieldKecamatan        FieldName = "kecamatan"
	FieldAgama            FieldName = "agama"
	FieldStatusPerkawinan FieldName = "statusPerkawinan"
	FieldPekerjaan        FieldName = "pekerjaan"
	FieldKewarganegaraan  FieldName = "kewarganegaraan"
	FieldBerlakuHingga    FieldName = "berlakuHingga"
)

// AllFields lists every field of the result contract in canonical order.
// MarshalJSON uses it to emit all keys, including fields without a result.
var AllFields = []FieldName{
	FieldNIK,
	FieldNama,
	FieldTempatLahir,
	FieldTanggalLahir,
	FieldJenisKelamin,
	FieldAlamat,
	FieldRtRw,
	FieldKelurahan,
	FieldKecamatan,
	FieldAgama,
	FieldStatusPerkawinan,
	FieldPekerjaan,
	FieldKewarganegaraan,
	FieldBerlakuHingga,
}

// FieldStatus is the outcome of extraction for a single field. It never
// carries identity meaning; it describes what happened to the text.
type FieldStatus string

const (
	// StatusOK means text was produced and passed structural validation.
	StatusOK FieldStatus = "ok"
	// StatusMissing means the field region or label was not found.
	StatusMissing FieldStatus = "missing"
	// StatusUnreadable means the field was found but recognition produced no
	// usable text.
	StatusUnreadable FieldStatus = "unreadable"
	// StatusInvalid means text was produced but fails structural validation.
	// The value is kept as recognized and never silently altered.
	StatusInvalid FieldStatus = "invalid"
)
