package parser

import (
	"strings"
	"sync"

	"ktp-ocr/pkg/ktp"
)

// pekerjaanWords are the words of the printed KTP pekerjaan vocabulary
// (the standard e-KTP occupation list). They are static printed card
// vocabulary, approved for committing; occupations are not person data.
// Kept as words, not phrases, so a joined reading segments into them the
// same way region names do.
var pekerjaanWords = strings.Fields(strings.ToUpper(strings.Join([]string{
	"Belum", "Tidak", "Bekerja", "Mengurus", "Rumah", "Tangga", "Pelajar", "Mahasiswa",
	"Pensiunan", "Pegawai", "Negeri", "Sipil", "PNS", "Aparatur", "Negara", "ASN",
	"Tentara", "Nasional", "Indonesia", "TNI", "Kepolisian", "RI", "POLRI", "Perdagangan",
	"Petani", "Pekebun", "Peternak", "Nelayan", "Perikanan", "Industri", "Konstruksi",
	"Transportasi", "Karyawan", "Swasta", "BUMN", "BUMD", "Honorer", "Buruh", "Harian",
	"Lepas", "Tani", "Perkebunan", "Pembantu", "Tukang", "Cukur", "Listrik", "Batu",
	"Kayu", "Sol", "Sepatu", "Las", "Pandai", "Besi", "Jahit", "Gigi", "Penata", "Rias",
	"Busana", "Rambut", "Mekanik", "Seniman", "Tabib", "Paraji", "Perancang", "Penerjemah",
	"Imam", "Masjid", "Pendeta", "Pastor", "Wartawan", "Ustadz", "Mubaligh", "Juru",
	"Masak", "Promotor", "Acara", "Anggota", "DPR-RI", "DPD", "BPK", "Presiden", "Wakil",
	"Mahkamah", "Konstitusi", "Kabinet", "Kementerian", "Duta", "Besar", "Kepala",
	"Perwakilan", "Gubernur", "Bupati", "Walikota", "DPRD", "Provinsi", "Kab", "Kota",
	"Dosen", "Guru", "Pilot", "Pengacara", "Notaris", "Arsitek", "Akuntan", "Konsultan",
	"Dokter", "Bidan", "Perawat", "Apoteker", "Psikiater", "Psikolog", "Penyiar",
	"Televisi", "Radio", "Pelaut", "Peneliti", "Sopir", "Pialang", "Paranormal",
	"Pedagang", "Perangkat", "Desa", "Biarawati", "Wiraswasta", "Lembaga", "Tinggi",
	"Lainnya", "Artis", "Atlet", "Chef", "Manajer", "Tenaga", "Usaha", "Operator",
	"Pekerja", "Pengolahan", "Kerajinan", "Teknisi", "Asisten", "Ahli", "Gembala",
	"Uskup", "Biarawan", "Pandita", "Pinandita", "Bhikkhu", "Xueshi", "Wenshi",
	"Jiaosheng", "Lainnya",
}, " ")))

// kewarganegaraanWords are the printed citizen field values.
var kewarganegaraanWords = []string{"WNI", "WNA", "INDONESIA", "ASING"}

// statusPerkawinanWords are the printed marital-status values.
var statusPerkawinanWords = []string{"BELUM", "KAWIN", "CERAI", "HIDUP", "MATI", "MENIKAH"}

// testWords, when non-nil (tests only), overrides the word set entirely.
var testWords map[string]bool

// fieldWords returns the known-word set for one field. The set is static
// printed card vocabulary (regions, occupations, fixed values), never
// person data; every word is uppercase ASCII.
func fieldWords(field ktp.FieldName) map[string]bool {
	if testWords != nil {
		return testWords
	}
	if set, ok := fieldWordsCache[field]; ok {
		return set
	}
	set := make(map[string]bool)
	switch field {
	case ktp.FieldPekerjaan:
		for _, w := range pekerjaanWords {
			set[strings.ToUpper(w)] = true
		}
	case ktp.FieldKewarganegaraan:
		for _, w := range kewarganegaraanWords {
			set[w] = true
		}
	case ktp.FieldStatusPerkawinan:
		for _, w := range statusPerkawinanWords {
			set[w] = true
		}
	default:
		for _, w := range regionWords() {
			set[w] = true
		}
	}
	fieldWordsCache[field] = set
	return set
}

var fieldWordsCache = map[ktp.FieldName]map[string]bool{}

// regionWords returns the known region-name words: every word of the
// official wilayah names (province, regency/city, district and village
// names) plus the administrative prefixes. Built once from the generated
// region table source, the same owner-approved dataset used by the
// validation package. Never person data: only place names.
func regionWords() []string {
	regionOnce.Do(func() {
		seen := make(map[string]bool)
		for _, w := range regionNameWords {
			w = strings.ToUpper(w)
			if len(w) >= minWordLen && !seen[w] {
				seen[w] = true
				regionWordsList = append(regionWordsList, w)
			}
		}
		// Jakarta is a printed birthplace but not a wilayah table name
		// (the capital is listed as its districts).
		regionWordsList = append(regionWordsList, "JAKARTA")
	})
	return regionWordsList
}

var (
	regionOnce      sync.Once
	regionWordsList []string
)
