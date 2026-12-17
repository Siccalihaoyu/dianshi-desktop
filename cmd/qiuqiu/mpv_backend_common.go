package main

import (
	"strings"
	"time"
)

// mediaOpenOptions carries per-file playback parameters in a way that does not
// depend on libmpv. The desktop build converts them to mygo-player's
// OpenOptions (see mpv_backend_desktop.go); platforms without a libmpv build
// (Android, plain Linux) simply never use them.
type mediaOpenOptions struct {
	Headers   map[string]string
	UserAgent string
	Referrer  string
	StartTime time.Duration
	Paused    bool
	Subtitles []string
}

// cacheRange is a buffered span of the demuxer cache, platform independent.
type cacheRange struct {
	Start time.Duration
	End   time.Duration
}

// openNativePlayer opens media with the native engine (libmpv) when the build
// has one. It stays nil on platforms mygo-player does not ship a libmpv build
// for, which is how the UI knows to fall back to the system player.
var openNativePlayer func(target string, opts mediaOpenOptions) (mediaPlayer, error)

// newNativeSeekPreview builds the native seek-preview decoder backend, or nil
// when the build has no native engine.
var newNativeSeekPreview func() seekPreviewBackend

// languageName maps an ISO 639 code to an English language name, covering the
// codes libmpv reports for audio and subtitle tracks.
func languageName(code string) string {
	c := strings.ToLower(strings.TrimSpace(code))
	if i := strings.IndexAny(c, "-_"); i > 0 {
		c = c[:i]
	}
	if name, ok := languageNames[c]; ok {
		return name
	}
	return strings.TrimSpace(code)
}

var languageNames = map[string]string{
	"aa": "Afar", "ab": "Abkhazian", "af": "Afrikaans", "am": "Amharic",
	"ar": "Arabic", "as": "Assamese", "ay": "Aymara", "az": "Azerbaijani",
	"ba": "Bashkir", "be": "Belarusian", "bg": "Bulgarian", "bh": "Bihari",
	"bi": "Bislama", "bn": "Bengali", "bo": "Tibetan", "br": "Breton",
	"bs": "Bosnian", "ca": "Catalan", "co": "Corsican", "cs": "Czech",
	"cy": "Welsh", "da": "Danish", "de": "German", "dz": "Dzongkha",
	"el": "Greek", "en": "English", "eo": "Esperanto", "es": "Spanish",
	"et": "Estonian", "eu": "Basque", "fa": "Persian", "fi": "Finnish",
	"fj": "Fijian", "fo": "Faroese", "fr": "French", "fy": "Western Frisian",
	"ga": "Irish", "gd": "Scottish Gaelic", "gl": "Galician", "gn": "Guarani",
	"gu": "Gujarati", "ha": "Hausa", "he": "Hebrew", "hi": "Hindi",
	"hr": "Croatian", "ht": "Haitian", "hu": "Hungarian", "hy": "Armenian",
	"id": "Indonesian", "is": "Icelandic", "it": "Italian", "iu": "Inuktitut",
	"ja": "Japanese", "jv": "Javanese", "ka": "Georgian", "kk": "Kazakh",
	"kl": "Kalaallisut", "km": "Khmer", "kn": "Kannada", "ko": "Korean",
	"ks": "Kashmiri", "ku": "Kurdish", "ky": "Kyrgyz", "la": "Latin",
	"lb": "Luxembourgish", "ln": "Lingala", "lo": "Lao", "lt": "Lithuanian",
	"lv": "Latvian", "mg": "Malagasy", "mi": "Maori", "mk": "Macedonian",
	"ml": "Malayalam", "mn": "Mongolian", "mr": "Marathi", "ms": "Malay",
	"mt": "Maltese", "my": "Burmese", "ne": "Nepali", "nl": "Dutch",
	"nb": "Norwegian Bokmål", "nn": "Norwegian Nynorsk", "no": "Norwegian",
	"oc": "Occitan", "om": "Oromo", "or": "Oriya", "pa": "Punjabi",
	"pl": "Polish", "ps": "Pashto", "pt": "Portuguese", "qu": "Quechua",
	"rm": "Romansh", "rn": "Kirundi", "ro": "Romanian", "ru": "Russian",
	"rw": "Kinyarwanda", "sa": "Sanskrit", "sd": "Sindhi", "sg": "Sango",
	"si": "Sinhala", "sk": "Slovak", "sl": "Slovenian", "sm": "Samoan",
	"sn": "Shona", "so": "Somali", "sq": "Albanian", "sr": "Serbian",
	"ss": "Swati", "st": "Southern Sotho", "su": "Sundanese", "sv": "Swedish",
	"sw": "Swahili", "ta": "Tamil", "te": "Telugu", "tg": "Tajik",
	"th": "Thai", "ti": "Tigrinya", "tk": "Turkmen", "tl": "Tagalog",
	"tn": "Tswana", "to": "Tonga", "tr": "Turkish", "ts": "Tsonga",
	"tt": "Tatar", "tw": "Twi", "ug": "Uyghur", "uk": "Ukrainian",
	"ur": "Urdu", "uz": "Uzbek", "vi": "Vietnamese", "wo": "Wolof",
	"xh": "Xhosa", "yi": "Yiddish", "yo": "Yoruba", "za": "Zhuang",
	"zh": "Chinese", "zu": "Zulu",
}
