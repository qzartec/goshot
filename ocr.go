package main

/*
#cgo pkg-config: tesseract
#cgo LDFLAGS: -Wl,-rpath,$ORIGIN/lib

#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>
#include <stdatomic.h>
#include <tesseract/capi.h>

typedef struct {
	atomic_int cancelled;
} goshot_cancel_flag;

static goshot_cancel_flag *goshot_cancel_new(void) {
	return (goshot_cancel_flag *)calloc(1, sizeof(goshot_cancel_flag));
}

static void goshot_cancel_free(goshot_cancel_flag *f) {
	free(f);
}

static void goshot_cancel(goshot_cancel_flag *f) {
	atomic_store_explicit(&f->cancelled, 1, memory_order_relaxed);
}

static void goshot_cancel_reset(goshot_cancel_flag *f) {
	atomic_store_explicit(&f->cancelled, 0, memory_order_relaxed);
}

static int goshot_cancelled(goshot_cancel_flag *f) {
	return atomic_load_explicit(&f->cancelled, memory_order_relaxed);
}

static bool goshot_cancel_cb(void *ctx, int words) {
	(void)words;
	return atomic_load_explicit(&((goshot_cancel_flag *)ctx)->cancelled, memory_order_relaxed) != 0;
}

static void goshot_monitor_init(ETEXT_DESC *monitor, goshot_cancel_flag *flag, int deadline_ms) {
	TessMonitorSetCancelThis(monitor, flag);
	TessMonitorSetCancelFunc(monitor, goshot_cancel_cb);
	TessMonitorSetDeadlineMSecs(monitor, deadline_ms);
}
*/
import "C"

import (
	"unsafe"
)

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/sys/unix"
)

const (
	ocrSchemaVersion          = 1
	ocrMaxModelBytes          = 64 << 20
	ocrModelTimeout           = 120 * time.Second
	ocrMaxConcurrentDownloads = 2
	ocrMaxInputPixels         = 16 << 20
	ocrRecognizeDeadline      = 15 * time.Second
)

type ocrConfig struct {
	Enabled       bool     `json:"enabled"`
	Languages     []string `json:"languages"`
	SchemaVersion int      `json:"schema_version"`
}

func defaultOCRConfig() *ocrConfig {
	return &ocrConfig{
		Enabled:       true,
		Languages:     []string{"eng", "rus"},
		SchemaVersion: ocrSchemaVersion,
	}
}

func cloneOCRConfig(c *ocrConfig) *ocrConfig {
	if c == nil {
		return nil
	}
	out := *c
	if c.Languages != nil {
		out.Languages = append([]string(nil), c.Languages...)
	}
	return &out
}

func normalizeOCRConfig(c *ocrConfig) *ocrConfig {
	if c == nil {
		return defaultOCRConfig()
	}
	out := &ocrConfig{Enabled: c.Enabled, SchemaVersion: c.SchemaVersion}
	if c.Languages == nil {
		out.Languages = defaultOCRConfig().Languages
	} else {
		out.Languages = append([]string{}, c.Languages...)
	}
	if out.SchemaVersion <= 0 {
		out.SchemaVersion = ocrSchemaVersion
	}
	return out
}

func validateOCRConfig(c *ocrConfig) error {
	if c == nil {
		return errors.New("Text recognition settings are missing")
	}
	if c.Enabled && len(c.Languages) == 0 {
		return errors.New("Select at least one recognition language")
	}
	seen := make(map[string]bool, len(c.Languages))
	for _, code := range c.Languages {
		if _, ok := ocrLanguageByCode(code); !ok {
			return fmt.Errorf("Unsupported recognition language: %s", code)
		}
		if seen[code] {
			return fmt.Errorf("Duplicate recognition language: %s", code)
		}
		seen[code] = true
	}
	return nil
}

type ocrLanguageInfo struct {
	Code   string
	Name   string
	Size   int64
	SHA256 string
}

var ocrLanguageCatalog = []ocrLanguageInfo{
	{Code: "afr", Name: "Afrikaans", Size: 2652786, SHA256: "126d480bfae95be2a911ed4916465e27bde75fea2da631e21b96762e5f239646"},
	{Code: "sqi", Name: "Albanian", Size: 1874705, SHA256: "1d89621d9afe8ddf35b403ecf8951edea52c3a960d241f287b1a7b2c5ba8daac"},
	{Code: "amh", Name: "Amharic", Size: 5470094, SHA256: "3ec3311833a108e07d58a1152b00c0cf1848752e4f85769d46e8ca2b718a2ccc"},
	{Code: "grc", Name: "Ancient Greek", Size: 2246328, SHA256: "57b735557eeb67503803cf9f99786dd0b62417931352601952a0b1a23b6c4759"},
	{Code: "ara", Name: "Arabic", Size: 1432056, SHA256: "e3206d3dc87fd50c24a0fb9f01838615911d25168f4e64415244b67d2bb3e729"},
	{Code: "hye", Name: "Armenian", Size: 3463717, SHA256: "b701d0d95799a716143dedb0197504e56f27a1bb133d6607ff5778c6988cb67c"},
	{Code: "asm", Name: "Assamese", Size: 2045427, SHA256: "299c7f6135ac72ca4820d4c39e3cf65b32b24127fc78c4938d11153adbb9fa77"},
	{Code: "aze", Name: "Azerbaijani", Size: 3524799, SHA256: "a365310848aecb739f19369cb3831d4660fcd9345d798e91a3042455f9ccc9f0"},
	{Code: "aze_cyrl", Name: "Azerbaijani (Cyrillic)", Size: 1943672, SHA256: "2e96ab67817819e14a3a2d6250261130457c8e78dde3077841ab391fe003551c"},
	{Code: "eus", Name: "Basque", Size: 5175921, SHA256: "40e7418296c355d9fd9ca843d115c51e740089e576e887443e61704823cd6624"},
	{Code: "bel", Name: "Belarusian", Size: 3692098, SHA256: "9c6668a0b202f3dcfe074b64620d108e1902ca7498a40b5a11b4a3da6112d58f"},
	{Code: "ben", Name: "Bengali", Size: 855841, SHA256: "31163084c279aaebd376216f0c3d5c17ad4b5fee8db49dae79c20000b5de5964"},
	{Code: "bos", Name: "Bosnian", Size: 2498242, SHA256: "6cc8cc87cf1afbfa6a41febb725dbadb14bed96a46685906440a6eb8a7892f04"},
	{Code: "bre", Name: "Breton", Size: 6335007, SHA256: "db8b31f76b986d63b82dfff9e84e252bf5f7dc53d9128167aaab18b3ec96dd49"},
	{Code: "bul", Name: "Bulgarian", Size: 1675212, SHA256: "aebc9b0fcc8cfaf8a9f38a02bb7b85052bd850744696a2c11cf0081820e5b21e"},
	{Code: "mya", Name: "Burmese", Size: 4640561, SHA256: "02aa6c25cfe9e583fa7b5d4131eac948f962308983f0f397df077dea58212b03"},
	{Code: "cat", Name: "Catalan", Size: 1146012, SHA256: "250db73cd5b380d2798581295dc12f20d0828cdb335a65d833d12dfdbf57117d"},
	{Code: "ceb", Name: "Cebuano", Size: 716214, SHA256: "346a39de801495c93ece6656d018d7d19d298af7db42d82ebae99dfe8ee14961"},
	{Code: "chr", Name: "Cherokee", Size: 374944, SHA256: "a4da60d844ebb9dbaeb8843a92290083c1fd275b167fc9c9686d790ccd311fab"},
	{Code: "chi_sim", Name: "Chinese (Simplified)", Size: 2469156, SHA256: "a5fcb6f0db1e1d6d8522f39db4e848f05984669172e584e8d76b6b3141e1f730"},
	{Code: "chi_sim_vert", Name: "Chinese (Simplified, vertical)", Size: 1927902, SHA256: "20590de84725bab69cde93bd6e8ed360a13cc5421a7e7364ddeb93e9af53d6da"},
	{Code: "chi_tra", Name: "Chinese (Traditional)", Size: 2366642, SHA256: "529c5b5797d64b126065cd55f2bb4c7fd7b15790798091b1ff259941a829330b"},
	{Code: "chi_tra_vert", Name: "Chinese (Traditional, vertical)", Size: 1824756, SHA256: "1df02a4b210e5c217b783819538b63e9dfe6904e2b5e53b62664f1b9f7a989d0"},
	{Code: "cos", Name: "Corsican", Size: 2299099, SHA256: "018952d1b4b3d4fd6ee5ebbacf90603c9cef6221951359937c274fe1f190f8d3"},
	{Code: "hrv", Name: "Croatian", Size: 4103348, SHA256: "9e515d9832ce259dbab550b1cc6b998f8b929faf2edacaaca981b05adb130571"},
	{Code: "ces", Name: "Czech", Size: 3795684, SHA256: "934bcaf97ef3348413263331131c9fa7f55f30db333c711929c124fb635f7e1b"},
	{Code: "dan", Name: "Danish", Size: 2580059, SHA256: "acb1fd074487a31d1294fcdfd7d7c673467ffd8aeacb2ccd61ebcbf04eb4e2fa"},
	{Code: "div", Name: "Dhivehi", Size: 1774535, SHA256: "06051412588963b34b663cc59a468dbf10753329f015ccd574ee711e8c6b84c3"},
	{Code: "nld", Name: "Dutch", Size: 6050296, SHA256: "ced0e5e046a84c908a6aa7accbef9a232c4a5d9a8276691b81c6ee64d02963f6"},
	{Code: "dzo", Name: "Dzongkha", Size: 449596, SHA256: "364d244fad3f8d4438c9f7ee7642b9b876a4620cf76c0115619b979d6bfef1fa"},
	{Code: "eng", Name: "English", Size: 4113088, SHA256: "7d4322bd2a7749724879683fc3912cb542f19906c83bcc1a52132556427170b2"},
	{Code: "epo", Name: "Esperanto", Size: 4728393, SHA256: "71181a6a07af3812aeedfa1aa993623424f4b8a6aac3e271b36ec11774e674d9"},
	{Code: "est", Name: "Estonian", Size: 4458101, SHA256: "515d4a773682b286369511e83fe412bcff16a92a886f99c761c1d760a7e30456"},
	{Code: "fao", Name: "Faroese", Size: 3439772, SHA256: "0ed46203c283c952b7de0530d1c6e6ac9a25a79773fb89cadd149275ffea9a80"},
	{Code: "fil", Name: "Filipino", Size: 1841715, SHA256: "2b17f68014ab44b88b5e2334ebcd0ce0090d9af7c6fbef6fab22e0bbd9a934dd"},
	{Code: "fin", Name: "Finnish", Size: 7865732, SHA256: "61a04cd62b507c3d9ae0e1cda399e6715ebf49dea9df47897c8acdcd3bd3e13c"},
	{Code: "fra", Name: "French", Size: 1130365, SHA256: "ced037562e8c80c13122dece28dd477d399af80911a28791a66a63ac1e3445ca"},
	{Code: "glg", Name: "Galician", Size: 2554555, SHA256: "7947619c5544d86849f563bd737ad90dbea9f5319fbd838c4747a7a1cd40b260"},
	{Code: "kat", Name: "Georgian", Size: 2524769, SHA256: "557abb6f1c68bc1b286f1bdd00bb6b82f85a427a91899807dab6c2f6c7986731"},
	{Code: "kat_old", Name: "Georgian (Old)", Size: 423167, SHA256: "7b77290303d5d88db6adc5b679d1eb876e3c62f64c8999e919bcb4608af379bc"},
	{Code: "deu", Name: "German", Size: 1525436, SHA256: "19d219bbb6672c869d20a9636c6816a81eb9a71796cb93ebe0cb1530e2cdb22d"},
	{Code: "deu_latf", Name: "German (Fraktur)", Size: 6423052, SHA256: "7cd1b541e9d3884b9546a7d292c4f349cdb45ff646b4b43166dfc5099a8ad1a1"},
	{Code: "guj", Name: "Gujarati", Size: 1418394, SHA256: "fa69658614b4946a9afae8853d67e0689838803dfa3d12c2e35ec53ee6f8df34"},
	{Code: "hat", Name: "Haitian", Size: 1976902, SHA256: "842e489a0e0eb12c72b5cb12e9e6624aae5928de1d097d76445474c263ce8b5a"},
	{Code: "heb", Name: "Hebrew", Size: 961404, SHA256: "11f9e43ab227f786352a50f75c94c2e9906f1baba86d93276da19da7ce0904db"},
	{Code: "hin", Name: "Hindi", Size: 1122751, SHA256: "4c73ffc59d497c186b19d1e90f5d721d678ea6b2e277b719bee4e2af12271825"},
	{Code: "hun", Name: "Hungarian", Size: 5296273, SHA256: "35067e7cfe102dcdc953f9a758fdfaa6296b17a1ee6d874ee780fa306430b9fb"},
	{Code: "isl", Name: "Icelandic", Size: 2278973, SHA256: "5ec828c363f3f0062c3caf08216677cf5f3c0c981b05fab445123a16b98f10a9"},
	{Code: "ind", Name: "Indonesian", Size: 1122661, SHA256: "69786901da87ab8766c1ea7fbb10b28f2110c14da3f6c8f2735df131fba95d88"},
	{Code: "iku", Name: "Inuktitut", Size: 2802266, SHA256: "81ef16ee0fa0a3548c8a2d1ff10786e3278b6720e51cefd9a81a506f52660223"},
	{Code: "gle", Name: "Irish", Size: 1181824, SHA256: "2fe9ba6119aac7e2a20d6cfb69ed91afe9520f41bc7e3a903f84280f2663858d"},
	{Code: "ita", Name: "Italian", Size: 2701314, SHA256: "b8f89e1e785118dac4d51ae042c029a64edb5c3ee42ef73027a6d412748d8827"},
	{Code: "ita_old", Name: "Italian (Old)", Size: 3286123, SHA256: "ee85de25acf70d5eeefdb3012424814a18ab368183099cc2c3f2fe2d3dce3b02"},
	{Code: "jpn", Name: "Japanese", Size: 2471260, SHA256: "1f5de9236d2e85f5fdf4b3c500f2d4926f8d9449f28f5394472d9e8d83b91b4d"},
	{Code: "jpn_vert", Name: "Japanese (vertical)", Size: 3037480, SHA256: "bf1e2640954691797e2dc14f38533e601b59ee37958698ae0f0b81dc6f09c71b"},
	{Code: "jav", Name: "Javanese", Size: 2982741, SHA256: "46107b6bed3bf2d9617e5e192e52524e368242543fead1a7175c363dddd400f2"},
	{Code: "kan", Name: "Kannada", Size: 3608331, SHA256: "bd31e6b6ae93271e3bcf5383d306d8eefbb91542937cd6d735a5930c970e61d8"},
	{Code: "kaz", Name: "Kazakh", Size: 4734644, SHA256: "fcc01eed3815a42b9c6321c4c9d3606f39b166cbf95ade98b7d8d12063eae53d"},
	{Code: "khm", Name: "Khmer", Size: 1446926, SHA256: "47f110575341b322052f3becbefee61a3ecf1ef549352b5d4d33d28afe30d099"},
	{Code: "kir", Name: "Kirghiz", Size: 9928497, SHA256: "9777956300900b528d26932cf80693f95e75143433fb851d567194bcc38a31ae"},
	{Code: "kor", Name: "Korean", Size: 1677415, SHA256: "6b85e11d9bbf07863b97b3523b1b112844c43e713df8b66418a081fd1060b3b2"},
	{Code: "kor_vert", Name: "Korean (vertical)", Size: 1113715, SHA256: "c28f19dee36927baba5215fb793a3c00fff3ef2cfbcaa100122401d8f4374869"},
	{Code: "kmr", Name: "Kurmanji", Size: 3568615, SHA256: "a3ef2daa828399ca8d6ae69edfa21ed21aa5abb3f868e2024d3235406312e7b6"},
	{Code: "lao", Name: "Lao", Size: 6386744, SHA256: "20124962e93e68121e02c49a949d1f9df5db87dd62e5e4aa578362ca532444f8"},
	{Code: "lat", Name: "Latin", Size: 3187463, SHA256: "3859d8ba60404f4b79830622625bbc76fb4ee2808eac1ad360ffa77f0a533328"},
	{Code: "lav", Name: "Latvian", Size: 2717247, SHA256: "7d9eaf22254b381f18b806cd6cb647862a397a7221adbce3e22cc421793a8847"},
	{Code: "lit", Name: "Lithuanian", Size: 3154896, SHA256: "1e383df5b055583bc01cb5764ecdf74c540753f2cb3f8205e7105361da4bc989"},
	{Code: "ltz", Name: "Luxembourgish", Size: 2606426, SHA256: "5516a78efa30c050da7eb0727fec3de59670c19735c00678a67fdad98e4b3ec1"},
	{Code: "mkd", Name: "Macedonian", Size: 1600188, SHA256: "58622bf154830fa62103359938564aeb8112b929759e22a48224f3ecfaac34c6"},
	{Code: "msa", Name: "Malay (macrolanguage)", Size: 1747801, SHA256: "e41a3e5febfec50c90371eb1cbb17a48b10cad387900e3420b1f134c1b766cba"},
	{Code: "mal", Name: "Malayalam", Size: 5275996, SHA256: "bd05cbf1b197e7810d2903419aedb06f9ef77bfedf50b358673c1d18d707cdb4"},
	{Code: "mlt", Name: "Maltese", Size: 2308796, SHA256: "3040b443d5d49e4183da0eaaf58d1033c3a616153d35d2342a56777f9bbb31c7"},
	{Code: "mri", Name: "Maori", Size: 862973, SHA256: "8552be985e8fa0210d6d815d736151d645089b590a56f2d92391fb864e8bf9c9"},
	{Code: "mar", Name: "Marathi", Size: 2118233, SHA256: "0ba3f2d116972e72fe9e176bc84c38e81dfb6670f4ed1f7f6c8e16a27da7cb61"},
	{Code: "enm", Name: "Middle English", Size: 3101551, SHA256: "d312ab5aafc9f99a78082c75e035b0873d2da6cb6d95cde03e219c1b26750034"},
	{Code: "frm", Name: "Middle French", Size: 2024948, SHA256: "3fe6eed7108136a85dbbf53baf23d9fb435afe1262323f5fba7711b6c6048728"},
	{Code: "ell", Name: "Modern Greek (1453-)", Size: 1419514, SHA256: "4fba8a0b461038d51f1c20d043d4f2ac38c4e778f1b90830847f7bd8fa3ba726"},
	{Code: "mon", Name: "Mongolian", Size: 2137042, SHA256: "a151a3806d61ac43619cd383896d551ba5c3b07388ffec6fc83c8c604d677570"},
	{Code: "nep", Name: "Nepali (macrolanguage)", Size: 1002911, SHA256: "280ba9450b4f21afbf5985e0de87857b75a972577c50ef0603c141ddde4f1cb8"},
	{Code: "nor", Name: "Norwegian", Size: 3610079, SHA256: "0451eb4f8049ae78196806bf878a389a2f40f1386fe038568cf4441226ba6ef2"},
	{Code: "oci", Name: "Occitan (post 1500)", Size: 6322087, SHA256: "747b9be4c5b80b4c730ce4f426a3b85060a1bb0de54cd566fcbdcb7f407940c9"},
	{Code: "ori", Name: "Odia", Size: 1480066, SHA256: "36f3135e61d501a3acfad41f5fe60b8e791274fff4c5375c969fdcca980cdbac"},
	{Code: "fas", Name: "Persian", Size: 431500, SHA256: "db1c0a91208aff00d3cf1ed2c1d23f76419afd5f024688b4f71adc3f2ce4a505"},
	{Code: "pol", Name: "Polish", Size: 4765518, SHA256: "c4476cdbc0e33d898d32345122b7be1cbf85ace15f920f06c7714756e1ef79b2"},
	{Code: "por", Name: "Portuguese", Size: 1982756, SHA256: "c4932b937207a9514b7514d518b931a99938c02a28a5a5a553f8599ed58b7deb"},
	{Code: "pan", Name: "Punjabi", Size: 497721, SHA256: "1ec0907fc3534065ea9ae190c6bb7ec9e5c74fd9d2fa996aaec7407f11ad8131"},
	{Code: "pus", Name: "Pushto", Size: 1772087, SHA256: "f15550bfe3a20ca781cf5afb7b2af6ee769c6521cf4bb990848e72856b484600"},
	{Code: "que", Name: "Quechua", Size: 5026336, SHA256: "9a3f78b010254ae237a7ca89e65e6d0c349221e437ac1575df1877e63a76bf57"},
	{Code: "ron", Name: "Romanian", Size: 2376323, SHA256: "9adfde6b51ba4b97efd10ea37c3070fd3fc2bad7815e81f5c3c198cd96216cc9"},
	{Code: "rus", Name: "Russian", Size: 3861738, SHA256: "e16e5e036cce1d9ec2b00063cf8b54472625b9e14d893a169e2b0dedeb4df225"},
	{Code: "san", Name: "Sanskrit", Size: 12404677, SHA256: "a399958921c64e7d2319369ade1e74b4db2577744ac5bfeabd16663cf743b91c"},
	{Code: "gla", Name: "Scottish Gaelic", Size: 3068307, SHA256: "cb7b206d9f56b601d1666683ea8a516c8bb9c04362dbb874fc9665b339b72adf"},
	{Code: "srp", Name: "Serbian", Size: 2149931, SHA256: "aa41ae3d9cc705e60d398ab38a5c3cc8b772c0d420c7d4f0859beb13d0e321b6"},
	{Code: "srp_latn", Name: "Serbian (Latin)", Size: 3281787, SHA256: "54b2e001bd8a336bdffc249c1487b8b7cb712f0a031f2551930ba050ebefa2a0"},
	{Code: "snd", Name: "Sindhi", Size: 1694035, SHA256: "f25cae3b325b0a6dc4dd5d8aeb3ac40b129a18bdd92666317022ee198f7878a7"},
	{Code: "sin", Name: "Sinhala", Size: 1727413, SHA256: "bc75c6df2375a30c9f7e759fa7d4b58ae3ecf9ce72668a702d01acb13e551422"},
	{Code: "slk", Name: "Slovak", Size: 4427661, SHA256: "fbcc400a9c74c6a13d922fcb1211b655d1b165387b675ed75cd2dbd756b974a5"},
	{Code: "slv", Name: "Slovenian", Size: 3003829, SHA256: "b937632c17ce5fdf20535d25feec044da10a0c4c8234f4302d5606fd671cf60d"},
	{Code: "spa", Name: "Spanish", Size: 2294433, SHA256: "6f2e04d02774a18f01bed44b1111f2cd7f3ba7ac9dc4373cd3f898a40ea6b464"},
	{Code: "spa_old", Name: "Spanish (Old)", Size: 2894755, SHA256: "11d89a6763ff134ef8f7e41b995974d36fba5d1a807156d3202d7bf991bb1823"},
	{Code: "sun", Name: "Sundanese", Size: 1369500, SHA256: "fa939213b005b3477a1032b7222f63cd0b0ac486f83fd9554caf653d6e6c6ffe"},
	{Code: "swa", Name: "Swahili (macrolanguage)", Size: 2167651, SHA256: "395439d1ec308535066cbaea9b15e0e4cc81f8609170af76ab7e7e8d3ec42f3e"},
	{Code: "swe", Name: "Swedish", Size: 4167034, SHA256: "f7304988d41f833efebcc2d529df54b1903ecebbc3da1faabd19a0fddd4fe586"},
	{Code: "syr", Name: "Syriac", Size: 2207208, SHA256: "7435b43466da8343619bdc43c4da8dc8581f21aab3337fa1bd22ed8a8c10af04"},
	{Code: "tgk", Name: "Tajik", Size: 2602685, SHA256: "7b32ed1374649b9b44b9a20ed07f1e86c1e1004c3bd11ce182496a47a18cb321"},
	{Code: "tam", Name: "Tamil", Size: 3237963, SHA256: "d02fbec24be4b07e32e80d0ccfc3b6b67a3c5d61c9d0a7c8532677990912c6ec"},
	{Code: "tat", Name: "Tatar", Size: 1072896, SHA256: "7ad946d753f4b9688e4e4bcf525a931f486da4aaa9020e32b6a7262718bdf093"},
	{Code: "tel", Name: "Telugu", Size: 2769654, SHA256: "d10691fddd5b67802e1c12800ebb321d3b8bcd8d24a2ac3ff206f93188c04ab5"},
	{Code: "tha", Name: "Thai", Size: 1072600, SHA256: "294227cc2d1292b0acb28d61d4115c88252b96d466ca90b417cf4cf0c67bf07c"},
	{Code: "bod", Name: "Tibetan", Size: 1966440, SHA256: "1aab1db8dae337dfc8fa0f94a1c137c47e4c7857c3e6b30093ec726cef912a0b"},
	{Code: "tir", Name: "Tigrinya", Size: 378822, SHA256: "73d7430c22a062b061f603a2c1d70c4ea4aa092f7a932a97921926e15b4fdb3d"},
	{Code: "ton", Name: "Tonga (Tonga Islands)", Size: 947249, SHA256: "23d36448a3c59499da59502419ffcaa279056fa369a0fa2c798e066321d01bd1"},
	{Code: "tur", Name: "Turkish", Size: 4550554, SHA256: "7393381111e1152420fc4092cb44eef4237580d21b92bf30d7d221aad192c6b7"},
	{Code: "uig", Name: "Uighur", Size: 2794272, SHA256: "163b360268c39fc69e0c0dc9299c06dfe7a6c51ef8f33766da75022217b69b22"},
	{Code: "ukr", Name: "Ukrainian", Size: 3825102, SHA256: "d59e53e2bded32f4445f124b4b00240fcac7e8044c003ab822ccb94f0b3db59b"},
	{Code: "urd", Name: "Urdu", Size: 1398718, SHA256: "62e8250ce2a994106e313a82e26a516a39e2cf159d0ce3c5b5008387fd0d555f"},
	{Code: "uzb", Name: "Uzbek", Size: 6470703, SHA256: "0e39021eefe692906b50d9bd22e580fa57fe43fa35db6846ad8b6369ddc21ea8"},
	{Code: "uzb_cyrl", Name: "Uzbek (Cyrillic)", Size: 1563501, SHA256: "a2fe0b3f0eb4a5e46252470160ad51cc5f3c4c0f390ba67d1911beb0dbe80cc8"},
	{Code: "vie", Name: "Vietnamese", Size: 531275, SHA256: "79df64caf7bcfb2a27df5042ecb6121e196eada34da774956995747636d5bfa1"},
	{Code: "cym", Name: "Welsh", Size: 2208919, SHA256: "7f6ee3374749645a7c92dfe773f5c3d6492194d371712ecfd775edc53c363fb4"},
	{Code: "fry", Name: "Western Frisian", Size: 1906018, SHA256: "7c9dbc47ef3848e33b623d1b927dd4d998ed39ff750fbc0f14aeb0f627b5da15"},
	{Code: "yid", Name: "Yiddish", Size: 545606, SHA256: "f9a3d74076460a505dc0c6b59a0f5bd1108c6436d570954223b3695988d1666d"},
	{Code: "yor", Name: "Yoruba", Size: 963400, SHA256: "17ab3855f1ba9056183759a84e4c11cebf417a7d3c8c2cdcc37537d7fbffba3d"},
}

var ocrManifestCommit = "87416418657359cb625c412a48b6e1d6d41c29bd"

func ocrLanguageByCode(code string) (ocrLanguageInfo, bool) {
	for _, l := range ocrLanguageCatalog {
		if l.Code == code {
			return l, true
		}
	}
	return ocrLanguageInfo{}, false
}

func ocrLanguageLabel(code string) string {
	if l, ok := ocrLanguageByCode(code); ok {
		return fmt.Sprintf("%s (%s)", l.Name, code)
	}
	return code
}

func ocrTessdataDir() string {
	if v := os.Getenv("GOSHOT_TESSDATA"); v != "" {
		return v
	}
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "goshot", "tesseract", "tessdata")
}

func ensureOCRDataDir(dir string) error {
	if dir == "" {
		return errors.New("cannot determine the OCR model directory")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return nil
}

func ocrModelPath(dir, code string) string {
	return filepath.Join(dir, code+".traineddata")
}

func verifyOCRModelFile(dir, code string) error {
	_, err := verifyOCRModelFileInfo(dir, code)
	return err
}

func verifyOCRModelFileInfo(dir, code string) (os.FileInfo, error) {
	info, ok := ocrLanguageByCode(code)
	if !ok {
		return nil, fmt.Errorf("Unsupported recognition language: %s", code)
	}
	if info.SHA256 == "" || info.Size <= 0 {
		return nil, fmt.Errorf("model manifest is incomplete for %s", code)
	}
	path := ocrModelPath(dir, code)
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		if errors.Is(err, unix.ELOOP) {
			return nil, fmt.Errorf("%s is not a regular file", code+".traineddata")
		}
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", code+".traineddata")
	}
	if st.Size() != info.Size {
		return nil, fmt.Errorf("%s has size %d, expected %d", code+".traineddata", st.Size(), info.Size)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(f, info.Size+1))
	if err != nil {
		return nil, err
	}
	if n != info.Size {
		return nil, fmt.Errorf("%s has size %d, expected %d", code+".traineddata", n, info.Size)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(sum, info.SHA256) {
		return nil, fmt.Errorf("%s failed the SHA-256 check", code+".traineddata")
	}
	return st, nil
}

func ocrModelInstalled(dir string, languages []string) bool {
	if dir == "" || len(languages) == 0 {
		return false
	}
	for _, code := range languages {
		if err := verifyOCRModelFile(dir, code); err != nil {
			return false
		}
	}
	return true
}

func missingOCRLanguages(dir string, languages []string) []string {
	var missing []string
	for _, code := range languages {
		if err := verifyOCRModelFile(dir, code); err != nil {
			missing = append(missing, code)
		}
	}
	return missing
}

func ocrModelStamp(dir string, languages []string) string {
	var b strings.Builder
	b.WriteString(ocrManifestCommit)
	b.WriteString("|")
	for _, code := range languages {
		st, err := os.Lstat(ocrModelPath(dir, code))
		if err != nil {
			b.WriteString(code + ":missing|")
			continue
		}
		fmt.Fprintf(&b, "%s:%d:%d|", code, st.Size(), st.ModTime().UnixNano())
	}
	return b.String()
}

type ocrResultKey struct {
	Revision uint64
	Crop     image.Rectangle
	Langs    string
	Models   string
}

func (k ocrResultKey) String() string {
	return fmt.Sprintf("rev=%d crop=%v langs=%s models=%s", k.Revision, k.Crop, k.Langs, k.Models)
}

func normalizeOCRText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.TrimSpace(s)
}

func ocrTextHasContent(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

type ocrClipboardCommand struct {
	bin  string
	args []string
}

var ocrClipboardCandidates = []ocrClipboardCommand{
	{"wl-copy", []string{"--type", "text/plain;charset=utf-8"}},
	{"xclip", []string{"-selection", "clipboard", "-t", "UTF8_STRING"}},
}

const ocrClipboardTotalTimeout = 10 * time.Second

var (
	ocrLookPath          = exec.LookPath
	ocrRunClipboard      = runOCRClipboardCommand
	ocrClipboardFirstTry = 6 * time.Second
)

func runOCRClipboardCommand(ctx context.Context, bin string, args []string, data []byte) error {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdin = bytes.NewReader(data)
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err == nil {
		defer devNull.Close()
		cmd.Stdout = devNull
		cmd.Stderr = devNull
	} else {
		cmd.Stdout = nil
		cmd.Stderr = nil
	}
	cmd.WaitDelay = 2 * time.Second
	return cmd.Run()
}

func copyOCRText(ctx context.Context, text string) error {
	if !ocrTextHasContent(text) {
		return errors.New("no recognized text to copy")
	}
	text = normalizeOCRText(text)
	overall, overallCancel := context.WithTimeout(ctx, ocrClipboardTotalTimeout)
	defer overallCancel()
	var lastErr error
	for i, c := range ocrClipboardCandidates {
		bin, err := ocrLookPath(c.bin)
		if err != nil {
			continue
		}
		budget := ocrClipboardTotalTimeout
		if i == 0 && len(ocrClipboardCandidates) > 1 {
			budget = ocrClipboardFirstTry
		}
		if deadline, ok := overall.Deadline(); ok {
			if remaining := time.Until(deadline); remaining < budget {
				budget = remaining
			}
		}
		if budget <= 0 {
			break
		}
		attemptCtx, cancel := context.WithTimeout(overall, budget)
		err = ocrRunClipboard(attemptCtx, bin, c.args, []byte(text))
		cancel()
		if err != nil {
			lastErr = fmt.Errorf("%s: %w", c.bin, err)
			continue
		}
		return nil
	}
	if lastErr != nil {
		return lastErr
	}
	return errors.New("wl-copy or xclip not found (install wl-clipboard/xclip)")
}

type ocrModelStatus int

const (
	ocrModelStateNotInstalled ocrModelStatus = iota
	ocrModelStateInstalled
	ocrModelStateDownloading
	ocrModelStateFailed
)

type ocrModelState struct {
	Status ocrModelStatus
	Done   int64
	Total  int64
	Err    string
}

func (s ocrModelState) label() string {
	switch s.Status {
	case ocrModelStateInstalled:
		return "Installed"
	case ocrModelStateDownloading:
		if s.Total > 0 {
			pct := s.Done * 100 / s.Total
			return fmt.Sprintf("Downloading %d%%", pct)
		}
		return "Downloading"
	case ocrModelStateFailed:
		if s.Err != "" {
			return "Failed: " + s.Err
		}
		return "Failed"
	default:
		return "Not installed"
	}
}

func ocrTotalBytes(codes []string) int64 {
	var total int64
	for _, code := range codes {
		if info, ok := ocrLanguageByCode(code); ok {
			total += info.Size
		}
	}
	return total
}

type ocrModelManager struct {
	dir    string
	verify func(dir, code string) error
	notify func()
	client *http.Client
	urlFor func(code string) (string, error)

	mu         sync.Mutex
	states     map[string]ocrModelState
	ctx        context.Context
	cancelFn   context.CancelFunc
	running    bool
	done       chan struct{}
	lastNotify time.Time
}

func newOCRModelManager(dir string, verify func(dir, code string) error, notify func()) *ocrModelManager {
	m := &ocrModelManager{
		dir:    dir,
		verify: verify,
		notify: notify,
		client: newOCRHTTPClient(),
		urlFor: ocrModelURL,
		states: map[string]ocrModelState{},
	}
	m.refresh()
	return m
}

func newOCRHTTPClient() *http.Client {
	return &http.Client{
		Timeout: ocrModelTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return validateOCRDownloadURL(req.URL)
		},
	}
}

func validateOCRDownloadURL(u *url.URL) error {
	if u.Scheme != "https" {
		return fmt.Errorf("insecure model download URL: %s", u.Scheme)
	}
	switch strings.ToLower(u.Hostname()) {
	case "raw.githubusercontent.com", "github.com":
		return nil
	}
	return fmt.Errorf("model download redirected to an untrusted host: %s", u.Hostname())
}

func ocrModelURL(code string) (string, error) {
	if _, ok := ocrLanguageByCode(code); !ok {
		return "", fmt.Errorf("Unsupported recognition language: %s", code)
	}
	if ocrManifestCommit == "" {
		return "", errors.New("the model source is not pinned")
	}
	return fmt.Sprintf("https://raw.githubusercontent.com/tesseract-ocr/tessdata_fast/%s/%s.traineddata",
		ocrManifestCommit, code), nil
}

func (m *ocrModelManager) refresh() {
	if m == nil {
		return
	}
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return
	}
	states := make(map[string]ocrModelState, len(ocrLanguageCatalog))
	for _, info := range ocrLanguageCatalog {
		state := ocrModelState{Status: ocrModelStateNotInstalled, Total: info.Size}
		if st, err := os.Lstat(ocrModelPath(m.dir, info.Code)); err == nil {
			if st.Mode().IsRegular() && st.Size() == info.Size {
				state.Status = ocrModelStateInstalled
				state.Done = info.Size
			} else {
				state.Status = ocrModelStateFailed
				state.Err = "file is damaged; download it again"
			}
		}
		states[info.Code] = state
	}
	m.states = states
	m.mu.Unlock()
}

func (m *ocrModelManager) snapshot() map[string]ocrModelState {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]ocrModelState, len(m.states))
	for k, v := range m.states {
		out[k] = v
	}
	return out
}

func (m *ocrModelManager) isRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

func (m *ocrModelManager) wait() <-chan struct{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.running {
		return m.done
	}
	closed := make(chan struct{})
	close(closed)
	return closed
}

func (m *ocrModelManager) changed(force bool) {
	if m.notify == nil {
		return
	}
	m.mu.Lock()
	if !force && time.Since(m.lastNotify) < 100*time.Millisecond {
		m.mu.Unlock()
		return
	}
	m.lastNotify = time.Now()
	fn := m.notify
	m.mu.Unlock()
	fn()
}

func (m *ocrModelManager) setState(code string, state ocrModelState, force bool) {
	m.mu.Lock()
	m.states[code] = state
	m.mu.Unlock()
	m.changed(force)
}

func (m *ocrModelManager) start(codes []string) error {
	if len(codes) == 0 {
		return errors.New("Select at least one language to download")
	}
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		return errors.New("a model download is already running")
	}
	m.mu.Unlock()

	var pending []string
	seen := map[string]bool{}
	for _, code := range codes {
		if _, ok := ocrLanguageByCode(code); !ok {
			return fmt.Errorf("Unsupported recognition language: %s", code)
		}
		if seen[code] {
			continue
		}
		seen[code] = true
		if verifyOCRModelFile(m.dir, code) != nil {
			pending = append(pending, code)
		}
	}
	if len(pending) == 0 {
		return errors.New("Selected languages are already installed")
	}
	if err := ensureOCRDataDir(m.dir); err != nil {
		return err
	}

	ctx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		cancel()
		return errors.New("a model download is already running")
	}
	m.running = true
	m.ctx = ctx
	m.cancelFn = cancel
	m.done = make(chan struct{})
	for _, code := range pending {
		info, _ := ocrLanguageByCode(code)
		m.states[code] = ocrModelState{Status: ocrModelStateDownloading, Total: info.Size}
	}
	m.mu.Unlock()
	m.changed(true)

	go m.run(ctx, pending)
	return nil
}

func (m *ocrModelManager) run(ctx context.Context, codes []string) {
	sem := make(chan struct{}, ocrMaxConcurrentDownloads)
	var wg sync.WaitGroup
	for _, code := range codes {
		wg.Add(1)
		go func(code string) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
			}
			m.downloadOne(ctx, code)
		}(code)
	}
	wg.Wait()

	m.mu.Lock()
	m.running = false
	done := m.done
	if m.cancelFn != nil {
		m.cancelFn()
	}
	m.cancelFn = nil
	m.ctx = nil
	m.mu.Unlock()
	if done != nil {
		close(done)
	}
	m.changed(true)
}

func (m *ocrModelManager) cancel() {
	m.mu.Lock()
	cancel := m.cancelFn
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (m *ocrModelManager) downloadOne(ctx context.Context, code string) {
	info, ok := ocrLanguageByCode(code)
	if !ok {
		m.setState(code, ocrModelState{Status: ocrModelStateFailed, Err: "unsupported language"}, true)
		return
	}
	if ctx.Err() != nil {
		m.setState(code, ocrModelState{Status: ocrModelStateNotInstalled, Total: info.Size, Err: "Download cancelled"}, true)
		return
	}
	if info.SHA256 == "" || info.Size <= 0 {
		m.setState(code, ocrModelState{Status: ocrModelStateFailed, Err: "model manifest is incomplete"}, true)
		return
	}
	if verifyOCRModelFile(m.dir, code) == nil {
		m.setState(code, ocrModelState{Status: ocrModelStateInstalled, Done: info.Size, Total: info.Size}, true)
		return
	}
	if err := ensureOCRDataDir(m.dir); err != nil {
		m.setState(code, ocrModelState{Status: ocrModelStateFailed, Err: "cannot create the model directory"}, true)
		return
	}

	target := ocrModelPath(m.dir, code)
	if st, err := os.Lstat(target); err == nil && (st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular()) {
		m.setState(code, ocrModelState{Status: ocrModelStateFailed, Err: "refusing to replace a link or directory"}, true)
		return
	}

	unlock, err := lockOCRModel(m.dir, code)
	if err != nil {
		m.setState(code, ocrModelState{Status: ocrModelStateFailed, Err: err.Error()}, true)
		return
	}
	defer unlock()

	if err := m.download(ctx, code, info); err != nil {
		if ctx.Err() != nil {
			m.setState(code, ocrModelState{Status: ocrModelStateNotInstalled, Total: info.Size, Err: "Download cancelled"}, true)
			return
		}
		m.setState(code, ocrModelState{Status: ocrModelStateFailed, Total: info.Size, Err: err.Error()}, true)
		return
	}
	m.setState(code, ocrModelState{Status: ocrModelStateInstalled, Done: info.Size, Total: info.Size}, true)
}

func (m *ocrModelManager) download(ctx context.Context, code string, info ocrLanguageInfo) error {
	src, err := m.urlFor(code)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "goshot/"+version)
	resp, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("server returned %s", resp.Status)
	}
	if resp.ContentLength > ocrMaxModelBytes {
		return fmt.Errorf("model exceeds the %d MiB limit", ocrMaxModelBytes>>20)
	}

	f, err := os.CreateTemp(m.dir, "."+code+"-*.part")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}

	h := sha256.New()
	counter := &ocrCountingReader{r: io.LimitReader(resp.Body, ocrMaxModelBytes+1), onRead: func(n int64) {
		m.setState(code, ocrModelState{Status: ocrModelStateDownloading, Done: n, Total: info.Size}, false)
	}}
	n, copyErr := io.Copy(io.MultiWriter(f, h), counter)
	syncErr := f.Sync()
	closeErr := f.Close()
	if copyErr != nil {
		return fmt.Errorf("download interrupted: %w", copyErr)
	}
	if err := errors.Join(syncErr, closeErr); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if n > ocrMaxModelBytes {
		return fmt.Errorf("model exceeds the %d MiB limit", ocrMaxModelBytes>>20)
	}
	if resp.ContentLength >= 0 && n != resp.ContentLength {
		return fmt.Errorf("received %d bytes, expected %d", n, resp.ContentLength)
	}
	if n != info.Size {
		return fmt.Errorf("received %d bytes, expected %d", n, info.Size)
	}
	sum := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(sum, info.SHA256) {
		return errors.New("SHA-256 mismatch")
	}

	if m.verify != nil {
		verifyDir, err := os.MkdirTemp(m.dir, ".verify-"+code+"-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(verifyDir)
		verifyPath := filepath.Join(verifyDir, code+".traineddata")
		if err := os.Link(tmp, verifyPath); err != nil {
			if err := copyOCRFile(tmp, verifyPath); err != nil {
				return err
			}
		}
		if err := m.verify(verifyDir, code); err != nil {
			return fmt.Errorf("the OCR engine rejected the downloaded model: %w", err)
		}
	}

	target := ocrModelPath(m.dir, code)
	if st, err := os.Lstat(target); err == nil && (st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular()) {
		return errors.New("refusing to replace a link or directory")
	}
	if err := os.Rename(tmp, target); err != nil {
		return err
	}
	if d, err := os.Open(m.dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

type ocrCountingReader struct {
	r      io.Reader
	n      int64
	onRead func(int64)
}

func (c *ocrCountingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		c.n += int64(n)
		if c.onRead != nil {
			c.onRead(c.n)
		}
	}
	return n, err
}

func copyOCRFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func lockOCRModel(dir, code string) (func(), error) {
	path := filepath.Join(dir, "."+code+".lock")
	fd, err := unix.Open(path, unix.O_CREAT|unix.O_RDWR|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0o600)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	if err := flockRetry(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, fmt.Errorf("%s is being downloaded by another process", code)
		}
		return nil, err
	}
	return func() {
		_ = flockRetry(fd, unix.LOCK_UN)
		_ = f.Close()
	}, nil
}

var errOCRCancelled = errors.New("text recognition cancelled")

type ocrEngine struct {
	api    *C.TessBaseAPI
	cancel *C.goshot_cancel_flag
}

func newOCREngine(dir string, languages []string) (*ocrEngine, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("the OCR model directory is not configured")
	}
	if len(languages) == 0 {
		return nil, errors.New("no recognition languages are selected")
	}
	for _, code := range languages {
		if strings.TrimSpace(code) == "" {
			return nil, errors.New("empty recognition language code")
		}
	}
	for _, code := range languages {
		if err := verifyOCRModelCached(dir, code); err != nil {
			return nil, fmt.Errorf("OCR models are damaged: %w", err)
		}
	}
	api := C.TessBaseAPICreate()
	if api == nil {
		return nil, errors.New("failed to create the OCR engine")
	}
	cdir := C.CString(dir)
	defer C.free(unsafe.Pointer(cdir))
	clangs := C.CString(strings.Join(languages, "+"))
	defer C.free(unsafe.Pointer(clangs))
	if rc := C.TessBaseAPIInit3(api, cdir, clangs); rc != 0 {
		C.TessBaseAPIDelete(api)
		return nil, fmt.Errorf("failed to load the OCR engine (init code %d)", int(rc))
	}
	C.TessBaseAPISetPageSegMode(api, C.PSM_AUTO)
	flag := C.goshot_cancel_new()
	if flag == nil {
		C.TessBaseAPIDelete(api)
		return nil, errors.New("failed to create the recognition cancellation flag")
	}
	return &ocrEngine{api: api, cancel: flag}, nil
}

func (e *ocrEngine) cancelRecognition() {
	if e == nil || e.cancel == nil {
		return
	}
	C.goshot_cancel(e.cancel)
}

func (e *ocrEngine) resetCancel() {
	if e == nil || e.cancel == nil {
		return
	}
	C.goshot_cancel_reset(e.cancel)
}

func (e *ocrEngine) Close() {
	if e == nil {
		return
	}
	if e.api != nil {
		C.TessBaseAPIEnd(e.api)
		C.TessBaseAPIDelete(e.api)
		e.api = nil
	}
	if e.cancel != nil {
		C.goshot_cancel_free(e.cancel)
		e.cancel = nil
	}
}

func (e *ocrEngine) recognize(img *image.RGBA) (string, error) {
	return e.recognizeWithReset(img, true)
}

func (e *ocrEngine) recognizeWithReset(img *image.RGBA, resetCancel bool) (string, error) {
	if e == nil || e.api == nil {
		return "", errors.New("the OCR engine is not available")
	}
	if img == nil {
		return "", errors.New("no image to recognize")
	}
	b := img.Bounds()
	width, height := b.Dx(), b.Dy()
	if width <= 0 || height <= 0 {
		return "", errors.New("no image to recognize")
	}
	if width > 32767 || height > 32767 {
		return "", errors.New("the selected area is too large for OCR (dimension exceeds 32767 px)")
	}
	if width*height > ocrMaxInputPixels {
		return "", fmt.Errorf("the selected area is too large for OCR (%d megapixels)", width*height>>20)
	}
	stride := width * 3
	total := stride * height
	buf := C.malloc(C.size_t(total))
	if buf == nil {
		return "", errors.New("failed to allocate the OCR image buffer")
	}
	defer C.free(buf)
	rgb := unsafe.Slice((*byte)(buf), total)
	for y := 0; y < height; y++ {
		src := img.Pix[img.PixOffset(b.Min.X, b.Min.Y+y):]
		dst := rgb[y*stride : (y+1)*stride]
		for x := 0; x < width; x++ {
			si := x * 4
			di := x * 3
			dst[di+0] = src[si+0]
			dst[di+1] = src[si+1]
			dst[di+2] = src[si+2]
		}
	}

	monitor := C.TessMonitorCreate()
	if monitor == nil {
		return "", errors.New("failed to create the recognition monitor")
	}
	defer C.TessMonitorDelete(monitor)
	C.goshot_monitor_init(monitor, e.cancel, C.int(ocrRecognizeDeadline/time.Millisecond))
	if resetCancel {
		C.goshot_cancel_reset(e.cancel)
	}
	C.TessBaseAPISetImage(e.api, (*C.uchar)(buf), C.int(width), C.int(height), 3, C.int(stride))
	defer C.TessBaseAPIClear(e.api)
	start := time.Now()
	rc := C.TessBaseAPIRecognize(e.api, monitor)
	if rc != 0 {
		if C.goshot_cancelled(e.cancel) != 0 {
			return "", errOCRCancelled
		}
		if time.Since(start) >= ocrRecognizeDeadline {
			return "", fmt.Errorf("text recognition timed out after %s", ocrRecognizeDeadline)
		}
		return "", fmt.Errorf("text recognition failed (code %d)", int(rc))
	}
	text := C.TessBaseAPIGetUTF8Text(e.api)
	if text == nil {
		return "", errors.New("failed to read recognized text")
	}
	defer C.TessDeleteText(text)
	return C.GoString(text), nil
}

func verifyTraineddataWithEngine(dir, code string) error {
	engine, err := newOCREngine(dir, []string{code})
	if err != nil {
		return err
	}
	engine.Close()
	return nil
}

type ocrJob struct {
	generation uint64
	key        ocrResultKey
	image      *image.RGBA
	dir        string
	languages  []string
	notify     func()
}

type ocrWorkerResult struct {
	generation uint64
	key        ocrResultKey
	text       string
	err        error
}

type ocrWorker struct {
	jobs    chan *ocrJob
	results chan ocrWorkerResult
	quit    chan struct{}
	done    chan struct{}

	mu        sync.Mutex
	running   uint64
	latestGen uint64
	cancelled bool
	stopped   bool
	engine    *ocrEngine
	engineKey string
	processFn func(*ocrJob) ocrWorkerResult
}

func newOCRWorker() *ocrWorker {
	w := &ocrWorker{
		jobs:    make(chan *ocrJob, 1),
		results: make(chan ocrWorkerResult, 4),
		quit:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	go w.loop()
	return w
}

func (w *ocrWorker) submit(job *ocrJob) {
	w.mu.Lock()
	if job.generation >= w.latestGen {
		w.latestGen = job.generation
		w.cancelled = false
	}
	if w.running != 0 && w.running < job.generation && w.engine != nil {
		w.engine.cancelRecognition()
	}
	w.mu.Unlock()
	select {
	case w.jobs <- job:
		return
	default:
	}
	select {
	case <-w.jobs:
	default:
	}
	select {
	case w.jobs <- job:
	default:
	}
}

func (w *ocrWorker) cancelCurrent() {
	w.mu.Lock()
	w.cancelled = true
	if w.engine != nil {
		w.engine.cancelRecognition()
	}
	w.mu.Unlock()
}

func (w *ocrWorker) busy() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.running != 0
}

func (w *ocrWorker) stop() {
	w.mu.Lock()
	w.stopped = true
	select {
	case <-w.quit:
	default:
		close(w.quit)
	}
	if w.engine != nil {
		w.engine.cancelRecognition()
	}
	w.mu.Unlock()
}

func (w *ocrWorker) wait() { <-w.done }

func (w *ocrWorker) loop() {
	defer close(w.done)
	for {
		select {
		case <-w.quit:
			w.closeEngine()
			return
		case job := <-w.jobs:
			w.mu.Lock()
			w.running = job.generation
			w.mu.Unlock()
			res := w.process(job)
			select {
			case w.results <- res:
			case <-w.quit:
				w.mu.Lock()
				w.running = 0
				w.mu.Unlock()
				w.closeEngine()
				return
			default:
				select {
				case <-w.results:
				default:
				}
				select {
				case w.results <- res:
				case <-w.quit:
					w.mu.Lock()
					w.running = 0
					w.mu.Unlock()
					w.closeEngine()
					return
				}
			}
			w.mu.Lock()
			w.running = 0
			w.mu.Unlock()
			if job.notify != nil {
				job.notify()
			}
		}
	}
}

func (w *ocrWorker) process(job *ocrJob) ocrWorkerResult {
	res := ocrWorkerResult{generation: job.generation, key: job.key}
	if w.processFn != nil {
		return w.processFn(job)
	}
	if job.image == nil {
		res.err = errors.New("no image to recognize")
		return res
	}
	key := job.dir + "\x00" + strings.Join(job.languages, "+") + "\x00" + job.key.Models
	w.mu.Lock()
	if w.stopped || w.cancelled || w.latestGen > job.generation {
		w.mu.Unlock()
		res.err = errOCRCancelled
		return res
	}
	var oldEngine *ocrEngine
	if w.engine != nil && w.engineKey != key {
		oldEngine = w.engine
		w.engine = nil
		w.engineKey = ""
	}
	engine := w.engine
	w.mu.Unlock()

	if oldEngine != nil {
		oldEngine.Close()
	}
	if engine == nil {
		created, err := newOCREngine(job.dir, job.languages)
		if err != nil {
			res.err = err
			return res
		}
		w.mu.Lock()
		if w.stopped {
			w.mu.Unlock()
			created.Close()
			res.err = errOCRCancelled
			return res
		}
		w.engine = created
		w.engineKey = key
		engine = created
		w.mu.Unlock()
	}

	w.mu.Lock()
	if w.stopped || w.cancelled || w.latestGen > job.generation {
		w.mu.Unlock()
		res.err = errOCRCancelled
		return res
	}
	engine.resetCancel()
	w.mu.Unlock()

	text, err := engine.recognizeWithReset(job.image, false)
	if err != nil {
		res.err = err
		return res
	}
	res.text = normalizeOCRText(text)
	return res
}

func (w *ocrWorker) closeEngine() {
	w.mu.Lock()
	engine := w.engine
	w.engine = nil
	w.engineKey = ""
	w.mu.Unlock()
	if engine != nil {
		engine.Close()
	}
}

type ocrStatus int

const (
	ocrStatusIdle ocrStatus = iota
	ocrStatusRecognizing
	ocrStatusReady
	ocrStatusEmpty
	ocrStatusUnavailable
	ocrStatusError
	ocrStatusCopying
	ocrStatusCopied
)

type ocrCopyResult struct {
	seq            uint64
	generation     uint64
	text           string
	selection      bool
	closeOnSuccess bool
	err            error
}

var ocrDebounceDelay = 350 * time.Millisecond

func (e *wlEditor) initOCR() {
	if e.ocrWorker == nil {
		e.ocrWorker = newOCRWorker()
	}
	e.ocrCopyDone = make(chan ocrCopyResult, 1)
	if e.ocrModels == nil {
		e.ocrModels = newOCRModelManager(ocrTessdataDir(), verifyTraineddataWithEngine, nil)
	}
	e.refreshOCRAvailability(true)
	if !e.ocrAvail {
		e.ocrStatus = ocrStatusUnavailable
	} else {
		e.ocrStatus = ocrStatusIdle
	}
	if !e.sel.Empty() {
		e.ocrSchedule()
	}
}

func (e *wlEditor) closeOCR() {
	if e.ocrWorker != nil {
		e.ocrWorker.stop()
		e.ocrWorker = nil
	}
	if e.ocrModels != nil {
		e.ocrModels.cancel()
		e.ocrModels = nil
	}
}

func (e *wlEditor) refreshOCRAvailability(deep bool) {
	defer e.syncOCRStatusWithAvailability()
	e.ocrAvail = false
	e.ocrAvailWhy = ""
	cfg := normalizeOCRConfig(e.ocrCfg)
	if !cfg.Enabled {
		e.ocrAvailWhy = "OCR is disabled"
		return
	}
	if len(cfg.Languages) == 0 {
		e.ocrAvailWhy = "No recognition languages are selected"
		return
	}
	dir := ocrTessdataDir()
	if dir == "" {
		e.ocrAvailWhy = "The OCR model directory is not available"
		return
	}
	for _, code := range cfg.Languages {
		info, ok := ocrLanguageByCode(code)
		if !ok {
			e.ocrAvailWhy = "Unsupported recognition language: " + code
			return
		}
		st, err := os.Lstat(ocrModelPath(dir, code))
		if err != nil {
			e.ocrAvailWhy = "OCR models are not installed"
			return
		}
		if !st.Mode().IsRegular() || st.Size() != info.Size {
			e.ocrAvailWhy = "OCR models are damaged"
			return
		}
		if deep {
			if err := verifyOCRModelFile(dir, code); err != nil {
				e.ocrAvailWhy = "OCR models are damaged"
				return
			}
		}
	}
	e.ocrAvail = true
	e.syncOCRStatusWithAvailability()
}

func (e *wlEditor) syncOCRStatusWithAvailability() {
	if !e.ocrAvail {
		e.ocrStatus = ocrStatusUnavailable
		e.ocrResultOK = false
		e.ocrText = ""
		e.ocrErrText = ""
		return
	}
	if e.ocrStatus == ocrStatusUnavailable {
		e.ocrStatus = ocrStatusIdle
	}
}

func (e *wlEditor) ocrSchedule() {
	if e.ocrCfg == nil {
		return
	}
	e.ocrInvalidate()
	if e.display == nil || e.closed == nil || e.done {
		return
	}
	generation := e.ocrGen
	e.after(ocrDebounceDelay, func() {
		if generation != e.ocrGen || e.done {
			return
		}
		e.startOCR()
		e.startBarcode()
	})
}

func (e *wlEditor) ocrInvalidate() {
	e.barcodeRecognized = false
	e.barcodeText, e.barcodeType = "", ""
	e.barcodeOpen = false
	e.ocrGen++
	e.ocrImageRev++
	e.ocrResultOK = false
	e.ocrText = ""
	e.ocrErrText = ""
	if e.ocrWorker != nil {
		e.ocrWorker.cancelCurrent()
	}
	e.refreshOCRAvailability(false)
	switch {
	case !e.ocrAvail:
		e.ocrStatus = ocrStatusUnavailable
	case e.sel.Empty():
		e.ocrStatus = ocrStatusIdle
	default:
		e.ocrStatus = ocrStatusRecognizing
	}
}

func (e *wlEditor) ocrSnapshot() (*image.RGBA, image.Rectangle, bool) {
	if e.frame == nil || e.sel.Empty() {
		return nil, image.Rectangle{}, false
	}
	bounds := e.sel.Intersect(image.Rect(0, 0, e.w, e.h))
	if bounds.Empty() {
		return nil, image.Rectangle{}, false
	}
	tmp := image.NewRGBA(bounds)
	saved := e.frame
	e.frame = tmp
	e.compose(false)
	e.frame = saved
	return tmp, bounds, true
}

func (e *wlEditor) ocrKeyFor(bounds image.Rectangle) ocrResultKey {
	cfg := normalizeOCRConfig(e.ocrCfg)
	return ocrResultKey{
		Revision: e.ocrImageRev,
		Crop:     bounds,
		Langs:    strings.Join(cfg.Languages, "+"),
		Models:   ocrModelStamp(ocrTessdataDir(), cfg.Languages),
	}
}

func (e *wlEditor) startOCR() {
	if e.ocrWorker == nil || e.done {
		return
	}
	e.refreshOCRAvailability(false)
	if !e.ocrAvail {
		e.ocrStatus = ocrStatusUnavailable
		e.composeUI()
		e.flush()
		return
	}
	if e.sel.Empty() {
		e.ocrStatus = ocrStatusIdle
		return
	}
	snapshot, bounds, ok := e.ocrSnapshot()
	if !ok {
		e.ocrStatus = ocrStatusEmpty
		e.composeUI()
		e.flush()
		return
	}
	cfg := normalizeOCRConfig(e.ocrCfg)
	dir := ocrTessdataDir()
	key := e.ocrKeyFor(bounds)
	if e.ocrResultOK && e.ocrKey == key {
		return
	}
	e.ocrKey = key
	e.ocrJobGen = e.ocrGen
	e.ocrStatus = ocrStatusRecognizing
	e.ocrPollUntil = time.Now().Add(ocrRecognizeDeadline + 5*time.Second)
	e.ocrWorker.submit(&ocrJob{
		generation: e.ocrGen,
		key:        key,
		image:      snapshot,
		dir:        dir,
		languages:  append([]string(nil), cfg.Languages...),
	})
	e.ocrPoll()
	e.composeUI()
	e.flush()
}

func (e *wlEditor) scheduleOCRPoll() {
	if e.display == nil || e.closed == nil || e.ocrPollScheduled {
		return
	}
	e.ocrPollScheduled = true
	e.after(50*time.Millisecond, func() {
		e.ocrPollScheduled = false
		e.ocrPoll()
	})
}

func (e *wlEditor) ocrPoll() {
	if e.ocrWorker == nil {
		return
	}
	applied := false
	for {
		select {
		case res := <-e.ocrWorker.results:
			if res.generation != e.ocrJobGen || res.generation != e.ocrGen {
				continue
			}
			applied = true
			if res.err != nil {
				if errors.Is(res.err, errOCRCancelled) {
					if e.ocrStatus == ocrStatusRecognizing {
						e.ocrStatus = ocrStatusIdle
					}
				} else {
					e.ocrStatus = ocrStatusError
					e.ocrErrText = res.err.Error()
				}
				continue
			}
			e.ocrText = res.text
			e.ocrKey = res.key
			e.ocrResultOK = true
			if ocrTextHasContent(res.text) {
				e.ocrStatus = ocrStatusReady
			} else {
				e.ocrStatus = ocrStatusEmpty
			}
		default:
			if applied {
				e.composeUI()
				e.flush()
				return
			}
			if e.ocrStatus == ocrStatusRecognizing {
				if time.Now().Before(e.ocrPollUntil) {
					e.scheduleOCRPoll()
				} else {
					e.ocrWorker.cancelCurrent()
					e.ocrStatus = ocrStatusError
					e.ocrErrText = "Text recognition timed out"
					e.composeUI()
					e.flush()
				}
			}
			return
		}
	}
}

func (e *wlEditor) scheduleOCRCopyPoll() {
	if e.display == nil || e.closed == nil || e.ocrCopyPollScheduled {
		return
	}
	e.ocrCopyPollScheduled = true
	e.after(50*time.Millisecond, func() {
		e.ocrCopyPollScheduled = false
		e.ocrCopyPoll()
	})
}

func (e *wlEditor) copyOCRResult() {
	if e.ocrStatus != ocrStatusReady || !ocrTextHasContent(e.ocrText) {
		return
	}
	e.refreshOCRAvailability(false)
	if !e.ocrAvail {
		e.ocrStatus = ocrStatusUnavailable
		e.ocrResultOK = false
		e.ocrText = ""
		e.composeUI()
		e.flush()
		return
	}
	text := e.ocrText
	generation := e.ocrGen
	e.ocrStatus = ocrStatusCopying
	e.ocrCopySeq++
	seq := e.ocrCopySeq
	e.ocrCopyUntil = time.Now().Add(ocrClipboardTotalTimeout + time.Second)
	doneCh := make(chan ocrCopyResult, 1)
	e.ocrCopyDone = doneCh
	go func() {
		err := copyOCRText(context.Background(), text)
		select {
		case doneCh <- ocrCopyResult{seq: seq, generation: generation, text: text, err: err}:
		default:
		}
	}()
	e.scheduleOCRCopyPoll()
	e.composeUI()
	e.flush()
}

func (e *wlEditor) ocrCopyPoll() {
	for {
		select {
		case res := <-e.ocrCopyDone:
			if res.generation != e.ocrGen || (res.seq != 0 && res.seq != e.ocrCopySeq) || e.ocrStatus != ocrStatusCopying {
				continue
			}
			if res.err != nil {
				e.ocrStatus = ocrStatusReady
				e.setOCRNotice("Failed to copy text")
			} else {
				e.ocrStatus = ocrStatusCopied
				if res.selection {
					e.ocrStatus = ocrStatusReady
					if res.closeOnSuccess {
						e.ocrPreview = nil
						e.ocrNotice = ""
						e.ocrNoticeTill = time.Time{}
					} else {
						e.restartOCRNoticeTimer()
					}
				} else {
					e.setOCRNotice("Recognized text copied to clipboard")
					e.ocrPreview = &ocrTextPreview{text: []rune(res.text), end: len([]rune(res.text))}
				}
				generation := e.ocrGen
				if e.display != nil && e.closed != nil {
					e.after(1200*time.Millisecond, func() {
						if generation != e.ocrGen || e.ocrStatus != ocrStatusCopied {
							return
						}
						e.ocrStatus = ocrStatusReady
						e.composeUI()
						e.flush()
					})
				} else {
					e.ocrStatus = ocrStatusReady
				}
			}
			e.composeUI()
			e.flush()
			return
		default:
			if e.ocrStatus == ocrStatusCopying && time.Now().Before(e.ocrCopyUntil) {
				if e.display != nil && e.closed != nil {
					e.scheduleOCRCopyPoll()
					return
				}
			}
			if e.ocrStatus == ocrStatusCopying {
				e.ocrStatus = ocrStatusReady
				e.setOCRNotice("Failed to copy text")
				e.composeUI()
				e.flush()
			}
			return
		}
	}
}

const ocrNoticeHold = 3 * time.Second
const ocrNoticeFade = 500 * time.Millisecond

func ocrNoticeOpacity(remaining time.Duration) uint8 {
	if remaining <= 0 {
		return 0
	}
	if remaining >= ocrNoticeFade {
		return 255
	}
	return uint8(255 * remaining / ocrNoticeFade)
}

func (e *wlEditor) setOCRNotice(text string) {
	e.ocrPreview = nil
	e.ocrNotice = text
	e.restartOCRNoticeTimer()
}

func (e *wlEditor) restartOCRNoticeTimer() {
	e.ocrNoticeTill = time.Now().Add(ocrNoticeHold + ocrNoticeFade)
	if e.display != nil && e.closed != nil && !e.ocrNoticeScheduled {
		e.ocrNoticeScheduled = true
		deadline := e.ocrNoticeTill
		e.after(ocrNoticeHold, func() { e.fadeOCRNotice(deadline) })
	}
}

func (e *wlEditor) fadeOCRNotice(deadline time.Time) {
	e.ocrNoticeScheduled = false
	if e.done {
		return
	}
	if e.ocrNoticeTill != deadline {
		if e.ocrNotice != "" && !e.ocrNoticeTill.IsZero() && e.display != nil && e.closed != nil {
			remaining := time.Until(e.ocrNoticeTill)
			delay := time.Second / 60
			if remaining > ocrNoticeFade {
				delay = remaining - ocrNoticeFade
			}
			e.ocrNoticeScheduled = true
			next := e.ocrNoticeTill
			e.after(delay, func() { e.fadeOCRNotice(next) })
		}
		return
	}
	if !time.Now().Before(deadline) {
		if e.ocrPreview != nil && e.ocrPreview.codeType == "" {
			e.done = true
		}
		e.ocrNotice = ""
		e.ocrPreview = nil
	} else if e.display != nil && e.closed != nil {
		e.ocrNoticeScheduled = true
		e.after(time.Second/60, func() { e.fadeOCRNotice(deadline) })
	}
	e.composeUI()
	e.flush()
}

func (e *wlEditor) ocrButtonState() (bool, string) {
	if e.sel.Empty() {
		return false, ""
	}
	if !e.ocrAvail {
		return false, "OCR unavailable. Right-click for Settings"
	}
	switch e.ocrStatus {
	case ocrStatusReady:
		return true, "Copy recognized text"
	case ocrStatusRecognizing:
		return false, "Recognizing text…"
	case ocrStatusEmpty:
		return false, "No text detected"
	case ocrStatusError:
		return false, "Text recognition failed"
	case ocrStatusCopying:
		return false, "Copying text…"
	case ocrStatusCopied:
		return false, "Text copied"
	default:
		return false, "Recognizing text…"
	}
}

const (
	settingsConfirmNone = iota
	settingsConfirmDownload
	settingsConfirmDelete
)

const (
	settingsHitClose = iota + 1
	settingsHitApply
	settingsHitCancel
	settingsHitDownload
	settingsHitCancelDownload
	settingsHitEnable
	settingsHitConfirmYes
	settingsHitConfirmNo
	settingsHitConfirmBody
	settingsHitLangButton
	settingsHitLangSearch
	settingsHitLangUp
	settingsHitLangDown
	settingsHitLangClose
	settingsHitLangPopup
	settingsHitLanguage
	settingsHitDeleteLanguage
)

type settingsHit struct {
	rect  image.Rectangle
	kind  int
	index int
	code  string
}

type settingsLangRow struct {
	delete image.Rectangle
	rect   image.Rectangle
	box    image.Rectangle
	code   string
}

type settingsView struct {
	panel, header, close image.Rectangle

	enableRow image.Rectangle
	enableBox image.Rectangle
	pathRow   image.Rectangle

	langButton image.Rectangle
	langSearch image.Rectangle
	langList   image.Rectangle
	langUp     image.Rectangle
	langDown   image.Rectangle
	langClose  image.Rectangle
	langRows   []settingsLangRow
	langRowH   int
	content    image.Rectangle

	sizeRow  image.Rectangle
	download image.Rectangle
	cancelDl image.Rectangle
	progress image.Rectangle

	apply  image.Rectangle
	cancel image.Rectangle
	note   image.Rectangle

	confirm      image.Rectangle
	confirmTitle image.Rectangle
	confirmBody  image.Rectangle
	confirmYes   image.Rectangle
	confirmNo    image.Rectangle

	hits []settingsHit
}

func (e *wlEditor) settingsFilteredLanguages() []ocrLanguageInfo {
	q := strings.ToLower(strings.TrimSpace(e.settingsSearch))
	if q == "" {
		return ocrLanguageCatalog
	}
	var out []ocrLanguageInfo
	for _, info := range ocrLanguageCatalog {
		if strings.Contains(strings.ToLower(info.Name), q) || strings.Contains(info.Code, q) {
			out = append(out, info)
		}
	}
	return out
}

func (e *wlEditor) settingsDraftLanguages() []string {
	if e.settingsDraft.OCR == nil {
		e.settingsDraft.OCR = normalizeOCRConfig(e.ocrCfg)
	}
	return e.settingsDraft.OCR.Languages
}

func (e *wlEditor) settingsHasLanguage(code string) bool {
	for _, c := range e.settingsDraftLanguages() {
		if c == code {
			return true
		}
	}
	return false
}

func (e *wlEditor) settingsModelState(code string) ocrModelState {
	if st, ok := e.settingsModels[code]; ok {
		return st
	}
	return ocrModelState{Status: ocrModelStateNotInstalled}
}

func (e *wlEditor) settingsLanguageSummary() string {
	langs := e.settingsDraftLanguages()
	if len(langs) == 0 {
		return "No languages selected"
	}
	names := make([]string, 0, len(langs))
	for _, code := range langs {
		if info, ok := ocrLanguageByCode(code); ok {
			names = append(names, info.Name)
		} else {
			names = append(names, code)
		}
	}
	if len(names) <= 2 {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%d selected: %s", len(names), names[0]+", "+names[1]+", …")
}

func (e *wlEditor) settingsVisibleLangCount(v settingsView) int {
	if v.langRowH <= 0 || v.langList.Dy() <= 0 {
		return 0
	}
	return max(1, v.langList.Dy()/v.langRowH)
}

func (e *wlEditor) settingsLangScrollBy(delta int) {
	e.settingsLangScroll += delta
	e.settingsLayout()
	e.composeUI()
	e.flush()
}

func (e *wlEditor) sdp(n int) int {
	u := e.settingsUnit
	if u <= 0 {
		u = e.drawScale()
	}
	return max(1, int(math.Round(float64(n)*u)))
}

const (
	settingsPanelBaseW = 820.0
	settingsPanelBaseH = 520.0
)

func (e *wlEditor) settingsLayout() settingsView {
	var v settingsView
	if e.w <= 0 || e.h <= 0 {
		return v
	}
	scale := e.drawScale()
	baseW := settingsPanelBaseW * scale
	baseH := settingsPanelBaseH * scale
	availW := float64(e.w) - 48*scale
	availH := float64(e.h) - 48*scale
	fit := 1.0
	if availW > 0 && baseW > 0 {
		fit = math.Min(fit, availW/baseW)
	}
	if availH > 0 && baseH > 0 {
		fit = math.Min(fit, availH/baseH)
	}
	if fit <= 0 {
		fit = 1
	}
	e.settingsUnit = scale * fit
	w := max(1, int(math.Round(baseW*fit)))
	h := max(1, int(math.Round(baseH*fit)))
	x := (e.w - w) / 2
	y := (e.h - h) / 2
	v.panel = image.Rect(x, y, x+w, y+h)
	headerH := e.sdp(46)
	v.header = image.Rect(x, y, x+w, y+headerH)
	v.close = image.Rect(x+w-e.sdp(42), y+e.sdp(7), x+w-e.sdp(10), y+e.sdp(39))

	pad := e.sdp(20)
	left := x + pad
	right := x + w - pad
	ry := y + headerH + e.sdp(12)

	v.enableRow = image.Rect(left, ry, right, ry+e.sdp(28))
	v.enableBox = image.Rect(left, ry+e.sdp(4), left+e.sdp(20), ry+e.sdp(24))
	ry += e.sdp(28) + e.sdp(8)

	v.pathRow = image.Rect(left, ry, right, ry+e.sdp(16))
	ry += e.sdp(16) + e.sdp(8)

	v.langButton = image.Rect(left, ry, right, ry+e.sdp(40))
	ry += e.sdp(40) + e.sdp(6)

	v.content = image.Rect(left, ry, right, ry+e.sdp(224))
	ry += e.sdp(224) + e.sdp(6)

	v.sizeRow = image.Rect(left, ry, right, ry+e.sdp(18))
	ry += e.sdp(18) + e.sdp(4)
	v.download = image.Rect(left, ry, left+(right-left-e.sdp(10))*60/100, ry+e.sdp(36))
	v.cancelDl = image.Rect(v.download.Max.X+e.sdp(10), ry, right, ry+e.sdp(36))
	v.progress = image.Rect(left, v.download.Max.Y+e.sdp(2), right, v.download.Max.Y+e.sdp(6))

	if e.settingsLangOpen {
		v.langSearch = image.Rect(v.content.Min.X, v.content.Min.Y, v.content.Max.X-e.sdp(42), v.content.Min.Y+e.sdp(34))
		v.langClose = image.Rect(v.content.Max.X-e.sdp(38), v.content.Min.Y, v.content.Max.X, v.content.Min.Y+e.sdp(34))
		v.langRowH = e.sdp(38)
		listTop := v.langSearch.Max.Y + e.sdp(4)
		v.langList = image.Rect(v.content.Min.X, listTop, v.content.Max.X, listTop+4*v.langRowH)
		list := e.settingsFilteredLanguages()
		maxScroll := max(0, len(list)-4)
		e.settingsLangScroll = clampInt(e.settingsLangScroll, 0, maxScroll)
		for i := 0; i < 4 && e.settingsLangScroll+i < len(list); i++ {
			row := image.Rect(v.langList.Min.X, v.langList.Min.Y+i*v.langRowH,
				v.langList.Max.X, v.langList.Min.Y+i*v.langRowH+v.langRowH)
			box := image.Rect(row.Min.X, row.Min.Y+e.sdp(8), row.Min.X+e.sdp(18), row.Min.Y+e.sdp(26))
			v.langRows = append(v.langRows, settingsLangRow{rect: row, box: box, code: list[e.settingsLangScroll+i].Code})
		}
		ry = v.langList.Max.Y + e.sdp(4)
		v.langUp = image.Rect(v.content.Min.X, ry, v.content.Min.X+e.sdp(30), ry+e.sdp(30))
		v.langDown = image.Rect(v.content.Min.X+e.sdp(36), ry, v.content.Min.X+e.sdp(66), ry+e.sdp(30))
	}

	v.cancel = image.Rect(x+w-pad-e.sdp(220), y+h-e.sdp(12)-e.sdp(38), x+w-pad-e.sdp(116), y+h-e.sdp(12))
	v.apply = image.Rect(x+w-pad-e.sdp(106), v.cancel.Min.Y, x+w-pad, v.cancel.Max.Y)
	v.note = image.Rect(left, v.cancel.Min.Y, v.cancel.Min.X-e.sdp(14), v.cancel.Max.Y)

	v.hits = []settingsHit{
		{rect: v.close, kind: settingsHitClose},
		{rect: v.apply, kind: settingsHitApply},
		{rect: v.cancel, kind: settingsHitCancel},
		{rect: v.download, kind: settingsHitDownload},
		{rect: v.cancelDl, kind: settingsHitCancelDownload},
		{rect: v.enableRow, kind: settingsHitEnable},
		{rect: v.langButton, kind: settingsHitLangButton},
	}
	if e.settingsLangOpen {
		v.hits = append(v.hits,
			settingsHit{rect: v.langSearch, kind: settingsHitLangSearch},
			settingsHit{rect: v.langClose, kind: settingsHitLangClose},
			settingsHit{rect: v.langUp, kind: settingsHitLangUp},
			settingsHit{rect: v.langDown, kind: settingsHitLangDown},
		)
		for i := range v.langRows {
			row := &v.langRows[i]
			if e.settingsModelState(row.code).Status == ocrModelStateInstalled {
				row.delete = image.Rect(row.rect.Max.X-e.sdp(64), row.rect.Min.Y, row.rect.Max.X, row.rect.Max.Y)
				v.hits = append(v.hits, settingsHit{rect: row.delete, kind: settingsHitDeleteLanguage, code: row.code})
			}
			v.hits = append(v.hits, settingsHit{rect: row.rect, kind: settingsHitLanguage, code: row.code})
		}
	}

	if e.settingsConfirm != settingsConfirmNone {
		cw := min(e.sdp(620), v.panel.Dx()-2*e.sdp(30))
		ch := e.sdp(260)
		cx := v.panel.Min.X + (v.panel.Dx()-cw)/2
		cy := v.panel.Min.Y + (v.panel.Dy()-ch)/2
		v.confirm = image.Rect(cx, cy, cx+cw, cy+ch)
		v.confirmTitle = image.Rect(cx+e.sdp(24), cy+e.sdp(22), cx+cw-e.sdp(24), cy+e.sdp(56))
		v.confirmBody = image.Rect(cx+e.sdp(24), cy+e.sdp(66), cx+cw-e.sdp(24), cy+ch-e.sdp(74))
		v.confirmNo = image.Rect(cx+cw-e.sdp(260), cy+ch-e.sdp(58), cx+cw-e.sdp(138), cy+ch-e.sdp(18))
		v.confirmYes = image.Rect(cx+cw-e.sdp(126), v.confirmNo.Min.Y, cx+cw-e.sdp(18), v.confirmNo.Max.Y)
		v.hits = append([]settingsHit{
			{rect: v.confirmYes, kind: settingsHitConfirmYes},
			{rect: v.confirmNo, kind: settingsHitConfirmNo},
			{rect: v.confirm, kind: settingsHitConfirmBody},
		}, v.hits...)
	}
	return v
}

func (e *wlEditor) settingsHitAt(p image.Point) (settingsHit, bool) {
	v := e.settingsLayout()
	for _, h := range v.hits {
		if p.In(h.rect) {
			return h, true
		}
	}
	return settingsHit{}, false
}

func (e *wlEditor) settingsHoverAt(p image.Point) {
	if !e.settingsOpen {
		return
	}
	hover := -1
	for i, h := range e.settingsLayout().hits {
		if p.In(h.rect) {
			hover = i
			break
		}
	}
	if hover == e.settingsHover {
		return
	}
	e.settingsHover = hover
	e.composeUI()
	e.flush()
}

func (e *wlEditor) openOCRSettings() {
	e.openSettings()
	e.settingsLangOpen = true
	e.settingsFocus = 1
	e.settingsSearch = ""
	e.settingsLangScroll = 0
	e.composeUI()
	e.flush()
}

func (e *wlEditor) openSettings() {
	if e.settingsOpen {
		return
	}
	e.commitText()
	e.settingsOpen = true
	e.settingsLangOpen = false
	e.settingsLangScroll = 0
	e.settingsConfirm = settingsConfirmNone
	e.settingsConfirmCode = ""
	e.settingsPendingApply = false
	e.settingsDraft = e.settings()
	e.settingsDraft.OCR = cloneOCRConfig(normalizeOCRConfig(e.ocrCfg))
	e.settingsSearch = ""
	e.settingsFocus = 0
	e.settingsError = ""
	e.settingsNotice = ""
	e.settingsHover = -1
	if e.ocrModels != nil {
		e.ocrModels.refresh()
		e.settingsModels = e.ocrModels.snapshot()
	}
	if e.settingsModels == nil {
		e.settingsModels = map[string]ocrModelState{}
	}
	e.refreshOCRAvailability(true)
	if e.ocrModels != nil && e.ocrModels.isRunning() {
		e.pollSettingsDownloads()
	}
	e.composeUI()
	e.flush()
}

func (e *wlEditor) closeSettings() {
	e.settingsOpen = false
	e.settingsLangOpen = false
	e.settingsConfirm = settingsConfirmNone
	e.settingsConfirmCode = ""
	e.settingsPendingApply = false
	e.settingsFocus = 0
	e.settingsHover = -1
	e.settingsError = ""
	e.settingsNotice = ""
	e.composeUI()
	e.flush()
}

func (e *wlEditor) settingsApply() {
	if e.ocrModels != nil && e.ocrModels.isRunning() {
		e.settingsError = "Wait for the download to finish"
		e.composeUI()
		e.flush()
		return
	}
	draft := e.settingsDraft
	draft.Thick = clampInt(draft.Thick, 2, 12)
	draft.TextSize = clampInt(draft.TextSize, 10, 64)
	draft.NumberSize = clampInt(draft.NumberSize, 10, 96)
	cfg := normalizeOCRConfig(draft.OCR)
	if err := validateOCRConfig(cfg); err != nil {
		e.settingsError = err.Error()
		e.composeUI()
		e.flush()
		return
	}
	if cfg.Enabled {
		if missing := missingOCRLanguages(ocrTessdataDir(), cfg.Languages); len(missing) > 0 {
			e.settingsConfirm = settingsConfirmDownload
			e.settingsPendingApply = true
			e.settingsLangOpen = false
			e.settingsFocus = 0
			e.settingsError = ""
			e.composeUI()
			e.flush()
			return
		}
	}
	draft.OCR = cfg
	if e.persist {
		if err := saveEditorSettingsNow(draft); err != nil {
			e.settingsError = "Failed to save settings"
			e.composeUI()
			e.flush()
			return
		}
	}
	beforeCfg := normalizeOCRConfig(e.ocrCfg)
	beforeStamp := ocrModelStamp(ocrTessdataDir(), beforeCfg.Languages)
	applyEditorSettings(e, draft)
	e.settingsOpen = false
	e.settingsLangOpen = false
	e.settingsError = ""
	e.settingsNotice = ""
	e.refreshOCRAvailability(true)
	afterCfg := normalizeOCRConfig(e.ocrCfg)
	if !sameOCRConfig(beforeCfg, afterCfg) || beforeStamp != ocrModelStamp(ocrTessdataDir(), afterCfg.Languages) {
		e.ocrSchedule()
	} else {
		e.composeUI()
		e.flush()
	}
}

func (e *wlEditor) settingsCancel() {
	e.settingsOpen = false
	e.settingsLangOpen = false
	e.settingsConfirm = settingsConfirmNone
	e.settingsConfirmCode = ""
	e.settingsPendingApply = false
	e.settingsFocus = 0
	e.settingsHover = -1
	e.settingsError = ""
	e.settingsNotice = ""
	e.refreshOCRAvailability(false)
	e.composeUI()
	e.flush()
}

func (e *wlEditor) settingsToggleLanguage(code string) {
	cfg := e.settingsDraft.OCR
	if cfg == nil {
		return
	}
	next := make([]string, 0, len(cfg.Languages)+1)
	found := false
	for _, c := range cfg.Languages {
		if c == code {
			found = true
			continue
		}
		next = append(next, c)
	}
	if !found {
		next = append(next, code)
	}
	ordered := make([]string, 0, len(next))
	for _, info := range ocrLanguageCatalog {
		for _, c := range next {
			if c == info.Code {
				ordered = append(ordered, c)
				break
			}
		}
	}
	cfg.Languages = ordered
	e.settingsError = ""
}

func (e *wlEditor) settingsMissingSelected() []string {
	cfg := normalizeOCRConfig(e.settingsDraft.OCR)
	var missing []string
	for _, code := range cfg.Languages {
		if e.settingsModelState(code).Status != ocrModelStateInstalled {
			missing = append(missing, code)
		}
	}
	return missing
}

func (e *wlEditor) settingsDownloadSelected() {
	if e.ocrModels == nil {
		e.settingsPendingApply = false
		e.settingsError = "The model manager is not available"
		e.composeUI()
		e.flush()
		return
	}
	cfg := normalizeOCRConfig(e.settingsDraft.OCR)
	if len(cfg.Languages) == 0 {
		e.settingsError = "Select at least one language to download"
		e.composeUI()
		e.flush()
		return
	}
	var missing []string
	for _, code := range cfg.Languages {
		if verifyOCRModelFile(ocrTessdataDir(), code) != nil {
			missing = append(missing, code)
		}
	}
	if len(missing) == 0 {
		e.settingsNotice = "All selected languages are installed"
		e.settingsError = ""
		if e.ocrModels != nil {
			e.ocrModels.refresh()
			e.settingsModels = e.ocrModels.snapshot()
		}
		if e.settingsPendingApply {
			e.settingsPendingApply = false
			e.settingsApply()
			return
		}
		e.composeUI()
		e.flush()
		return
	}
	if err := e.ocrModels.start(missing); err != nil {
		e.settingsPendingApply = false
		e.settingsError = err.Error()
		e.composeUI()
		e.flush()
		return
	}
	e.settingsError = ""
	e.settingsNotice = "Downloading selected languages…"
	e.pollSettingsDownloads()
}

func (e *wlEditor) pollSettingsDownloads() {
	if e.ocrModels == nil || !e.settingsOpen {
		return
	}
	e.settingsModels = e.ocrModels.snapshot()
	if e.ocrModels.isRunning() {
		e.composeUI()
		e.flush()
		if e.display != nil && e.closed != nil && !e.settingsPollScheduled {
			e.settingsPollScheduled = true
			e.after(120*time.Millisecond, func() {
				e.settingsPollScheduled = false
				e.pollSettingsDownloads()
			})
		}
		return
	}
	e.ocrModels.refresh()
	e.settingsModels = e.ocrModels.snapshot()
	e.refreshOCRAvailability(true)
	if e.settingsPendingApply {
		e.settingsPendingApply = false
		if len(missingOCRLanguages(ocrTessdataDir(), normalizeOCRConfig(e.settingsDraft.OCR).Languages)) == 0 {
			e.settingsApply()
			return
		}
		e.settingsError = "Failed to download selected languages"
		e.settingsNotice = ""
		e.composeUI()
		e.flush()
		return
	}
	failed := false
	for _, code := range normalizeOCRConfig(e.settingsDraft.OCR).Languages {
		if st := e.settingsModelState(code); st.Status == ocrModelStateFailed {
			failed = true
		}
	}
	if failed {
		e.settingsNotice = ""
	} else {
		e.settingsNotice = "Selected languages are installed"
	}
	e.composeUI()
	e.flush()
}

func (e *wlEditor) settingsPress(p image.Point, button int) {
	if e.settingsConfirm != settingsConfirmNone {
		if button == 3 {
			e.confirmSettingsNo()
			return
		}
		if button != 1 {
			return
		}
		if h, ok := e.settingsHitAt(p); ok {
			switch h.kind {
			case settingsHitConfirmYes:
				e.confirmSettingsYes()
			case settingsHitConfirmNo:
				e.confirmSettingsNo()
			}
		}
		return
	}
	if button == 3 {
		if e.settingsLangOpen {
			e.settingsLangOpen = false
			e.composeUI()
			e.flush()
			return
		}
		e.settingsCancel()
		return
	}
	if button != 1 {
		return
	}
	h, ok := e.settingsHitAt(p)
	if !ok {
		if e.settingsLangOpen {
			e.settingsLangOpen = false
		}
		e.settingsFocus = 0
		e.composeUI()
		e.flush()
		return
	}
	if h.kind != settingsHitLangSearch {
		e.settingsFocus = 0
	}
	if e.settingsLangOpen && h.kind != settingsHitLangButton &&
		h.kind != settingsHitLangSearch && h.kind != settingsHitLangClose &&
		h.kind != settingsHitLangUp && h.kind != settingsHitLangDown &&
		h.kind != settingsHitLanguage && h.kind != settingsHitLangPopup {
		e.settingsLangOpen = false
	}
	switch h.kind {
	case settingsHitClose, settingsHitCancel:
		e.settingsCancel()
	case settingsHitApply:
		e.settingsApply()
	case settingsHitEnable:
		if e.settingsDraft.OCR == nil {
			e.settingsDraft.OCR = normalizeOCRConfig(e.ocrCfg)
		}
		e.settingsDraft.OCR.Enabled = !e.settingsDraft.OCR.Enabled
		e.settingsError = ""
	case settingsHitLangButton:
		e.settingsLangOpen = !e.settingsLangOpen
		if e.settingsLangOpen {
			e.settingsSearch = ""
			e.settingsLangScroll = 0
			e.settingsFocus = 1
		} else {
			e.settingsFocus = 0
		}
	case settingsHitLangSearch:
		e.settingsFocus = 1
	case settingsHitLangClose:
		e.settingsLangOpen = false
		e.settingsFocus = 0
	case settingsHitLangPopup:
		e.settingsFocus = 0
	case settingsHitLangUp:
		e.settingsLangScrollBy(-max(1, e.settingsVisibleLangCount(e.settingsLayout())/2))
		return
	case settingsHitLangDown:
		e.settingsLangScrollBy(max(1, e.settingsVisibleLangCount(e.settingsLayout())/2))
		return
	case settingsHitDeleteLanguage:
		if e.settingsModelState(h.code).Status == ocrModelStateInstalled {
			e.settingsConfirm = settingsConfirmDelete
			e.settingsConfirmCode = h.code
			e.settingsLangOpen = false
			e.settingsFocus = 0
			e.composeUI()
			e.flush()
			return
		}
	case settingsHitLanguage:
		e.settingsToggleLanguage(h.code)
		e.settingsFocus = 0
	case settingsHitDownload:
		e.settingsDownloadSelected()
	case settingsHitCancelDownload:
		if e.ocrModels != nil {
			e.ocrModels.cancel()
			e.settingsNotice = "Cancelling download…"
		}
	default:
		return
	}
	e.composeUI()
	e.flush()
}

func removeOCRCode(langs []string, code string) ([]string, bool) {
	out := make([]string, 0, len(langs))
	removed := false
	for _, c := range langs {
		if c == code {
			removed = true
			continue
		}
		out = append(out, c)
	}
	return out, removed
}

func deleteOCRModel(dir, code string) error {
	if _, ok := ocrLanguageByCode(code); !ok {
		return fmt.Errorf("Unsupported recognition language: %s", code)
	}
	path := ocrModelPath(dir, code)
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSymlink != 0 || !st.Mode().IsRegular() {
		return fmt.Errorf("refusing to delete a non-regular model file")
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	evictOCRModelCache(path)
	return nil
}

func (e *wlEditor) confirmSettingsYes() {
	switch e.settingsConfirm {
	case settingsConfirmDownload:
		e.settingsConfirm = settingsConfirmNone
		e.settingsPendingApply = true
		e.settingsDownloadSelected()
	case settingsConfirmDelete:
		code := e.settingsConfirmCode
		e.settingsConfirm = settingsConfirmNone
		e.settingsConfirmCode = ""
		if err := deleteOCRModel(ocrTessdataDir(), code); err != nil {
			e.settingsError = "Failed to delete the language file"
			e.composeUI()
			e.flush()
			return
		}
		if e.settingsModels != nil {
			e.settingsModels[code] = ocrModelState{Status: ocrModelStateNotInstalled}
		}
		if e.settingsDraft.OCR != nil {
			e.settingsDraft.OCR.Languages, _ = removeOCRCode(e.settingsDraft.OCR.Languages, code)
		}
		cfg := normalizeOCRConfig(e.ocrCfg)
		if next, removed := removeOCRCode(cfg.Languages, code); removed {
			cfg.Languages = next
			if len(cfg.Languages) == 0 {
				cfg.Enabled = false
			}
			e.ocrCfg = cfg
			if e.persist {
				_ = saveEditorSettingsNow(e.settings())
			}
		}
		if e.ocrModels != nil {
			e.ocrModels.refresh()
			e.settingsModels = e.ocrModels.snapshot()
		}
		e.settingsLangOpen = true
		e.settingsError = ""
		e.settingsNotice = fmt.Sprintf("Language deleted: %s", ocrLanguageLabel(code))
		e.refreshOCRAvailability(true)
		e.ocrSchedule()
		e.composeUI()
		e.flush()
	}
}

func (e *wlEditor) confirmSettingsNo() {
	was := e.settingsConfirm
	e.settingsConfirm = settingsConfirmNone
	e.settingsConfirmCode = ""
	if was == settingsConfirmDownload && e.settingsPendingApply {
		cfg := normalizeOCRConfig(e.settingsDraft.OCR)
		if missing := missingOCRLanguages(ocrTessdataDir(), cfg.Languages); len(missing) > 0 {
			labels := make([]string, len(missing))
			for i, code := range missing {
				labels[i] = ocrLanguageLabel(code)
			}
			e.settingsError = "Install the selected languages first: " + strings.Join(labels, ", ")
		}
	}
	e.settingsPendingApply = false
	e.composeUI()
	e.flush()
}

func languageCountLabel(n int) string {
	if n == 1 {
		return "1 language"
	}
	return fmt.Sprintf("%d languages", n)
}

func (e *wlEditor) settingsSelectedProgress() (done, total int64) {
	cfg := normalizeOCRConfig(e.settingsDraft.OCR)
	for _, code := range cfg.Languages {
		st := e.settingsModelState(code)
		if st.Total <= 0 {
			if info, ok := ocrLanguageByCode(code); ok {
				st.Total = info.Size
			}
		}
		if st.Total <= 0 {
			continue
		}
		total += st.Total
		d := st.Done
		if d > st.Total {
			d = st.Total
		}
		done += d
	}
	return done, total
}

func (e *wlEditor) settingsKey(code uint32) {
	if e.settingsConfirm != settingsConfirmNone {
		switch code {
		case 1:
			e.confirmSettingsNo()
		case 28:
			if e.settingsConfirm != settingsConfirmDelete {
				e.confirmSettingsYes()
			}
		}
		return
	}
	if e.settingsLangOpen {
		switch code {
		case 1, 28:
			e.settingsLangOpen = false
			e.settingsFocus = 0
		case 103:
			e.moveSettingsLanguage(-1)
			return
		case 108:
			e.moveSettingsLanguage(1)
			return
		case 57:
			list := e.settingsFilteredLanguages()
			if len(list) > 0 {
				e.settingsLanguageIndex = clampInt(e.settingsLanguageIndex, 0, len(list)-1)
				e.settingsToggleLanguage(list[e.settingsLanguageIndex].Code)
			}
		case 14:
			r := []rune(e.settingsSearch)
			if len(r) > 0 {
				e.settingsSearch = string(r[:len(r)-1])
				e.settingsLangScroll = 0
			}
		case 111:
			e.settingsSearch = ""
			e.settingsLangScroll = 0
		default:
			if e.settingsFocus == 1 {
				if r, ok := e.keyRune(code); ok && r >= 32 && !e.ctrl {
					if len([]rune(e.settingsSearch)) < 40 {
						e.settingsSearch += string(r)
						e.settingsLangScroll = 0
					}
				}
			}
		}
		e.composeUI()
		e.flush()
		return
	}
	if code == 1 {
		e.settingsCancel()
		return
	}
	if code == 28 {
		e.settingsApply()
		return
	}
}

func sameOCRConfig(a, b *ocrConfig) bool {
	a, b = normalizeOCRConfig(a), normalizeOCRConfig(b)
	if a.Enabled != b.Enabled || len(a.Languages) != len(b.Languages) {
		return false
	}
	for i := range a.Languages {
		if a.Languages[i] != b.Languages[i] {
			return false
		}
	}
	return true
}

func (e *wlEditor) drawSettingsPanel(dst *image.RGBA) {
	if !e.settingsOpen {
		return
	}
	v := e.settingsLayout()
	if v.panel.Empty() {
		return
	}
	fillRect(dst, image.Rect(0, 0, e.w, e.h), color.RGBA{0, 0, 0, 160})
	fillRoundRect(dst, v.panel, e.sdp(14), color.RGBA{0x17, 0x18, 0x1c, 0xfb})
	drawRoundRectOutline(dst, v.panel, e.sdp(14), colBarBor)
	drawText(dst, "OCR settings", image.Pt(v.panel.Min.X+e.sdp(20), v.header.Min.Y+e.sdp(35)), colWhite, e.sdp(24))
	drawLine(dst, image.Pt(v.header.Min.X+e.sdp(14), v.header.Max.Y), image.Pt(v.header.Max.X-e.sdp(14), v.header.Max.Y), 1, colBarBor)

	if e.settingsHover >= 0 && e.settingsHover < len(v.hits) && v.hits[e.settingsHover].kind == settingsHitClose {
		fillRoundRect(dst, v.close, e.sdp(7), colHover)
	}
	cx, cy := rectCenter(v.close)
	drawLine(dst, image.Pt(cx-e.sdp(7), cy-e.sdp(7)), image.Pt(cx+e.sdp(7), cy+e.sdp(7)), e.sdp(2), colWhite)
	drawLine(dst, image.Pt(cx+e.sdp(7), cy-e.sdp(7)), image.Pt(cx-e.sdp(7), cy+e.sdp(7)), e.sdp(2), colWhite)

	cfg := normalizeOCRConfig(e.settingsDraft.OCR)
	e.drawSettingsCheckbox(dst, v.enableBox, cfg.Enabled)
	drawText(dst, "Enable OCR", image.Pt(v.enableBox.Max.X+e.sdp(10), v.enableRow.Min.Y+e.sdp(23)), colWhite, e.sdp(16))

	path := shortenHome(ocrTessdataDir())
	if path == "" {
		path = "No model directory"
	}
	drawText(dst, truncateText("Models: "+path, e.sdp(12), v.pathRow.Dx()), image.Pt(v.pathRow.Min.X, v.pathRow.Min.Y+e.sdp(15)), colorDimText, e.sdp(12))

	fillRoundRect(dst, v.langButton, e.sdp(8), color.RGBA{0x10, 0x11, 0x15, 0xff})
	border := colBarBor
	if e.settingsLangOpen {
		border = colAccent
	}
	drawRoundRectOutline(dst, v.langButton, e.sdp(8), border)
	drawText(dst, "Languages", image.Pt(v.langButton.Min.X+e.sdp(12), v.langButton.Min.Y+e.sdp(17)), colorDimText, e.sdp(12))
	drawText(dst, truncateText(e.settingsLanguageSummary(), e.sdp(15), v.langButton.Dx()-e.sdp(58)), image.Pt(v.langButton.Min.X+e.sdp(12), v.langButton.Min.Y+e.sdp(37)), colWhite, e.sdp(15))
	acx := v.langButton.Max.X - e.sdp(20)
	acy := v.langButton.Min.Y + v.langButton.Dy()/2
	sign := 1
	if e.settingsLangOpen {
		sign = -1
	}
	drawLine(dst, image.Pt(acx-e.sdp(5), acy-sign*e.sdp(2)), image.Pt(acx, acy+sign*e.sdp(3)), e.sdp(2), colWhite)
	drawLine(dst, image.Pt(acx, acy+sign*e.sdp(3)), image.Pt(acx+e.sdp(5), acy-sign*e.sdp(2)), e.sdp(2), colWhite)

	if e.settingsLangOpen {
		e.drawSettingsLanguageList(dst, v)
	} else {
		e.drawSettingsSelectedLanguages(dst, v)
	}

	missing := e.settingsMissingSelected()
	var total int64
	for _, code := range missing {
		if info, ok := ocrLanguageByCode(code); ok {
			total += info.Size
		}
	}
	sizeText := "All selected languages are installed"
	if len(missing) > 0 {
		sizeText = fmt.Sprintf("Download size: %s (%s)", humanBytes(int(total)), languageCountLabel(len(missing)))
	}
	downloading := e.ocrModels != nil && e.ocrModels.isRunning()
	if downloading {
		if done, total := e.settingsSelectedProgress(); total > 0 {
			sizeText = fmt.Sprintf("Downloading %d%%", int(done*100/total))
		}
	}
	drawText(dst, truncateText(sizeText, e.sdp(13), v.sizeRow.Dx()), image.Pt(v.sizeRow.Min.X, v.sizeRow.Min.Y+e.sdp(15)), colorDimText, e.sdp(13))

	dlLabel := "Download selected languages"
	if downloading {
		dlLabel = "Downloading…"
	}
	e.drawSettingsButton(dst, v, v.download, dlLabel, false, len(missing) > 0 && !downloading, len(missing) > 0 && !downloading)
	e.drawSettingsButton(dst, v, v.cancelDl, "Cancel download", false, downloading, downloading)

	if downloading {
		if done, total := e.settingsSelectedProgress(); total > 0 && !v.progress.Empty() {
			fillRoundRect(dst, v.progress, e.sdp(5), color.RGBA{0x2a, 0x2c, 0x31, 0xff})
			fw := int(int64(v.progress.Dx()) * done / total)
			if fw > 0 {
				fillRoundRect(dst, image.Rect(v.progress.Min.X, v.progress.Min.Y, v.progress.Min.X+fw, v.progress.Max.Y), e.sdp(5), colAccent)
			}
			pct := int(done * 100 / total)
			drawText(dst, fmt.Sprintf("Downloading %d%%", pct), image.Pt(v.progress.Min.X, v.progress.Max.Y+e.sdp(17)), colorDimText, e.sdp(12))
		}
	}

	e.drawSettingsButton(dst, v, v.cancel, "Cancel", false, true, true)
	e.drawSettingsButton(dst, v, v.apply, "Apply", true, !downloading, !downloading)

	note := e.settingsNotice
	noteCol := colorDimText
	if e.settingsError != "" {
		note = e.settingsError
		noteCol = colAccent
	}
	if note != "" {
		drawText(dst, truncateText(note, e.sdp(13), v.note.Dx()), image.Pt(v.note.Min.X, v.note.Min.Y+e.sdp(23)), noteCol, e.sdp(13))
	}

	if e.settingsConfirm != settingsConfirmNone {
		e.drawSettingsConfirm(dst, v)
	}
}

func (e *wlEditor) drawSettingsSelectedLanguages(dst *image.RGBA, v settingsView) {
	langs := e.settingsDraftLanguages()
	drawText(dst, "Selected languages", image.Pt(v.content.Min.X, v.content.Min.Y+e.sdp(14)), colorDimText, e.sdp(12))
	if len(langs) == 0 {
		drawText(dst, "No languages selected", image.Pt(v.content.Min.X, v.content.Min.Y+e.sdp(40)), colWhite, e.sdp(15))
		drawText(dst, "Click Languages to choose recognition languages.", image.Pt(v.content.Min.X, v.content.Min.Y+e.sdp(66)), colorDimText, e.sdp(12))
		drawText(dst, "Recognition runs locally; screenshots are never uploaded.", image.Pt(v.content.Min.X, v.content.Min.Y+e.sdp(90)), colorDimText, e.sdp(12))
		return
	}
	rowH := e.sdp(34)
	y := v.content.Min.Y + e.sdp(22)
	maxRows := 4
	if len(langs) < maxRows {
		maxRows = len(langs)
	}
	for i := 0; i < maxRows; i++ {
		code := langs[i]
		info, _ := ocrLanguageByCode(code)
		box := image.Rect(v.content.Min.X, y+e.sdp(5), v.content.Min.X+e.sdp(18), y+e.sdp(23))
		e.drawSettingsCheckbox(dst, box, true)
		drawText(dst, truncateText(fmt.Sprintf("%s (%s)", info.Name, code), e.sdp(14), v.content.Dx()-e.sdp(180)), image.Pt(box.Max.X+e.sdp(8), y+e.sdp(20)), colWhite, e.sdp(14))
		st := e.settingsModelState(code)
		stCol := colorDimText
		if st.Status == ocrModelStateInstalled {
			stCol = color.RGBA{0x66, 0xd6, 0x7a, 0xff}
		}
		stText := st.label()
		sw := textWidthSize(stText, e.sdp(11))
		drawText(dst, truncateText(stText, e.sdp(11), v.content.Dx()/3), image.Pt(v.content.Max.X-sw-e.sdp(8), y+e.sdp(19)), stCol, e.sdp(11))
		y += rowH
	}
	extra := 0
	if len(langs) > maxRows {
		extra = len(langs) - maxRows
	}
	installedCount := 0
	for _, info := range ocrLanguageCatalog {
		if e.settingsModelState(info.Code).Status == ocrModelStateInstalled {
			installedCount++
		}
	}
	infoY := y + e.sdp(6)
	if infoY+e.sdp(36) < v.content.Max.Y-e.sdp(24) {
		drawText(dst, fmt.Sprintf("%d of %d language models installed", installedCount, len(ocrLanguageCatalog)), image.Pt(v.content.Min.X, infoY+e.sdp(12)), colorDimText, e.sdp(12))
		drawText(dst, "Recognition runs locally; screenshots are never uploaded.", image.Pt(v.content.Min.X, infoY+e.sdp(30)), colorDimText, e.sdp(12))
	}
	hint := "Click Languages to change the selection"
	if extra > 0 {
		hint = fmt.Sprintf("+%d more. Click Languages to change the selection", extra)
	}
	drawText(dst, truncateText(hint, e.sdp(12), v.content.Dx()), image.Pt(v.content.Min.X, v.content.Max.Y-e.sdp(8)), colorDimText, e.sdp(12))
}

func (e *wlEditor) drawSettingsLanguageList(dst *image.RGBA, v settingsView) {
	fillRoundRect(dst, image.Rect(v.langSearch.Min.X, v.langSearch.Min.Y, v.langList.Max.X, v.langList.Max.Y), e.sdp(8), color.RGBA{0x12, 0x13, 0x17, 0xff})
	fillRoundRect(dst, v.langSearch, e.sdp(7), color.RGBA{0x1a, 0x1b, 0x20, 0xff})
	drawRoundRectOutline(dst, v.langSearch, e.sdp(7), colBarBor)
	text := e.settingsSearch
	col := colWhite
	if text == "" {
		text = "Search languages"
		col = colorDimText
	}
	size := e.sdp(15)
	drawText(dst, truncateText(text, size, v.langSearch.Dx()-e.sdp(18)), image.Pt(v.langSearch.Min.X+e.sdp(9), v.langSearch.Min.Y+e.sdp(25)), col, size)
	if e.settingsFocus == 1 {
		tw := 0
		if e.settingsSearch != "" {
			tw = textWidthSize(truncateText(text, size, v.langSearch.Dx()-e.sdp(18)), size)
		}
		lx := v.langSearch.Min.X + e.sdp(9) + tw + e.sdp(2)
		drawLine(dst, image.Pt(lx, v.langSearch.Min.Y+e.sdp(9)), image.Pt(lx, v.langSearch.Max.Y-e.sdp(9)), 1, colWhite)
	}
	ccx, ccy := rectCenter(v.langClose)
	drawLine(dst, image.Pt(ccx-e.sdp(7), ccy-e.sdp(7)), image.Pt(ccx+e.sdp(7), ccy+e.sdp(7)), e.sdp(2), colorDimText)
	drawLine(dst, image.Pt(ccx+e.sdp(7), ccy-e.sdp(7)), image.Pt(ccx-e.sdp(7), ccy+e.sdp(7)), e.sdp(2), colorDimText)

	list := e.settingsFilteredLanguages()
	for _, row := range v.langRows {
		hovered := e.settingsHover >= 0 && e.settingsHover < len(v.hits) && v.hits[e.settingsHover].rect == row.rect
		if hovered || (e.settingsLanguageIndex >= 0 && e.settingsLanguageIndex < len(list) && list[e.settingsLanguageIndex].Code == row.code) {
			fillRoundRect(dst, row.rect, e.sdp(6), colHover)
		}
		info, _ := ocrLanguageByCode(row.code)
		e.drawSettingsCheckbox(dst, row.box, e.settingsHasLanguage(row.code))
		st := e.settingsModelState(row.code)
		stText := st.label()
		if !row.delete.Empty() {
			stText = "Delete"
		}
		stW := textWidthSize(truncateText(stText, e.sdp(11), v.langList.Dx()/2), e.sdp(11))
		nameW := v.langList.Dx() - e.sdp(52) - stW
		drawText(dst, truncateText(fmt.Sprintf("%s (%s)", info.Name, row.code), e.sdp(14), nameW), image.Pt(row.box.Max.X+e.sdp(8), row.rect.Min.Y+e.sdp(22)), colWhite, e.sdp(14))
		stCol := colorDimText
		switch st.Status {
		case ocrModelStateInstalled:
			stCol = color.RGBA{0x66, 0xd6, 0x7a, 0xff}
		case ocrModelStateDownloading:
			stCol = color.RGBA{0xff, 0xc4, 0x00, 0xff}
		case ocrModelStateFailed:
			stCol = colAccent
		}
		drawText(dst, truncateText(stText, e.sdp(11), stW), image.Pt(row.rect.Max.X-stW-e.sdp(8), row.rect.Min.Y+e.sdp(21)), stCol, e.sdp(11))
	}

	visible := e.settingsVisibleLangCount(v)
	count := fmt.Sprintf("%d–%d of %d", min(e.settingsLangScroll+1, len(list)), min(e.settingsLangScroll+visible, len(list)), len(list))
	cw := textWidthSize(count, e.sdp(12))
	drawText(dst, count, image.Pt(v.langList.Max.X-cw, v.langUp.Min.Y+e.sdp(20)), colorDimText, e.sdp(12))
	for _, b := range []struct {
		r    image.Rectangle
		down bool
	}{{v.langUp, false}, {v.langDown, true}} {
		cx, cy := rectCenter(b.r)
		dir := -1
		if b.down {
			dir = 1
		}
		drawLine(dst, image.Pt(cx-e.sdp(6), cy-dir*e.sdp(3)), image.Pt(cx, cy+dir*e.sdp(3)), e.sdp(2), colWhite)
		drawLine(dst, image.Pt(cx, cy+dir*e.sdp(3)), image.Pt(cx+e.sdp(6), cy-dir*e.sdp(3)), e.sdp(2), colWhite)
	}

	if len(list) > visible && v.langList.Dx() > 0 {
		track := image.Rect(v.langList.Max.X-e.sdp(5), v.langList.Min.Y, v.langList.Max.X-e.sdp(2), v.langList.Max.Y)
		fillRoundRect(dst, track, e.sdp(2), color.RGBA{0x2a, 0x2c, 0x31, 0xff})
		hh := max(e.sdp(18), track.Dy()*visible/len(list))
		off := 0
		if maxScroll := len(list) - visible; maxScroll > 0 {
			off = (track.Dy() - hh) * e.settingsLangScroll / maxScroll
		}
		thumb := image.Rect(track.Min.X, track.Min.Y+off, track.Max.X, track.Min.Y+off+hh)
		fillRoundRect(dst, thumb, e.sdp(2), color.RGBA{0x8a, 0x8d, 0x94, 0xff})
	}
}

func (e *wlEditor) drawSettingsConfirm(dst *image.RGBA, v settingsView) {
	if v.confirm.Empty() {
		return
	}
	fillRect(dst, v.panel, color.RGBA{0, 0, 0, 170})
	fillRoundRect(dst, v.confirm, e.sdp(12), color.RGBA{0x1b, 0x1c, 0x20, 0xfd})
	drawRoundRectOutline(dst, v.confirm, e.sdp(12), colBarBor)
	title := "Download languages?"
	line1 := "Some selected languages are not installed."
	line2 := "Download them now?"
	yes := "Download"
	if e.settingsConfirm == settingsConfirmDelete {
		title = "Delete language?"
		line1 = fmt.Sprintf("Delete %s from this computer?", ocrLanguageLabel(e.settingsConfirmCode))
		line2 = "The local model file will be removed."
		yes = "Delete"
	}
	drawText(dst, title, image.Pt(v.confirmTitle.Min.X, v.confirmTitle.Min.Y+e.sdp(22)), colWhite, e.sdp(20))
	drawText(dst, truncateText(line1, e.sdp(14), v.confirmBody.Dx()), image.Pt(v.confirmBody.Min.X, v.confirmBody.Min.Y+e.sdp(18)), colWhite, e.sdp(14))
	drawText(dst, truncateText(line2, e.sdp(14), v.confirmBody.Dx()), image.Pt(v.confirmBody.Min.X, v.confirmBody.Min.Y+e.sdp(42)), colorDimText, e.sdp(14))
	e.drawSettingsButton(dst, v, v.confirmNo, "Cancel", false, true, true)
	e.drawSettingsButton(dst, v, v.confirmYes, yes, true, true, true)
}

func (e *wlEditor) ocrNoticeRect() image.Rectangle {
	if e.ocrNotice == "" {
		return image.Rectangle{}
	}
	if e.ocrPreview != nil {
		w, h := min(e.dp(760), e.w-e.dp(32)), min(e.dp(420), e.h-e.dp(32))
		return image.Rect((e.w-w)/2, (e.h-h)/2, (e.w+w)/2, (e.h+h)/2)
	}
	w := min(e.w, textWidthSize(e.ocrNotice, e.dp(24))+e.dp(48))
	h := e.dp(60)
	x := (e.w - w) / 2
	y := (e.h - h) / 2
	return image.Rect(x, y, x+w, y+h)
}

func (e *wlEditor) drawOCRNotice(dst *image.RGBA) {
	alpha := ocrNoticeOpacity(time.Until(e.ocrNoticeTill))
	if e.ocrNotice == "" || alpha == 0 {
		return
	}
	r := e.ocrNoticeRect()
	layer := image.NewRGBA(r)
	fillRoundRect(layer, r, e.dp(16), color.RGBA{0x1d, 0x1e, 0x21, 0xf7})
	drawRoundRectOutline(layer, r, e.dp(16), colAccent)
	if e.ocrPreview != nil {
		e.drawOCRPreview(layer)
	} else {
		drawText(layer, e.ocrNotice, image.Pt(r.Min.X+e.dp(24), r.Min.Y+r.Dy()/2+e.dp(24)/3), colWhite, e.dp(24))
	}
	draw.DrawMask(dst, r, layer, r.Min, image.NewUniform(color.Alpha{A: alpha}), image.Point{}, draw.Over)
}

func shortenHome(path string) string {
	home, err := os.UserHomeDir()
	if err == nil && home != "" && strings.HasPrefix(path, home) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

func truncateText(s string, size, maxWidth int) string {
	if maxWidth <= 0 || textWidthSize(s, size) <= maxWidth {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && textWidthSize(string(r)+"…", size) > maxWidth {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}

func (e *wlEditor) drawSettingsCheckbox(dst *image.RGBA, box image.Rectangle, checked bool) {
	drawRoundRectOutline(dst, box, e.sdp(3), colBarBor)
	if !checked {
		return
	}
	inner := box.Inset(e.sdp(3))
	fillRect(dst, inner, colAccent)
	drawLine(dst, image.Pt(box.Min.X+e.sdp(5), box.Min.Y+box.Dy()/2), image.Pt(box.Min.X+box.Dx()/2, box.Max.Y-e.sdp(4)), e.sdp(2), colWhite)
	drawLine(dst, image.Pt(box.Min.X+box.Dx()/2, box.Max.Y-e.sdp(4)), image.Pt(box.Max.X-e.sdp(3), box.Min.Y+e.sdp(4)), e.sdp(2), colWhite)
}

func (e *wlEditor) drawSettingsButton(dst *image.RGBA, v settingsView, r image.Rectangle, label string, primary, enabled, hoverable bool) {
	if r.Empty() {
		return
	}
	fill := color.RGBA{0x2a, 0x2c, 0x31, 0xff}
	border := colBarBor
	text := colWhite
	if primary && enabled {
		fill = colAccent
		border = colAccent
	}
	hovered := false
	if hoverable && enabled && e.settingsHover >= 0 && e.settingsHover < len(v.hits) {
		hovered = v.hits[e.settingsHover].rect == r
	}
	if hovered {
		fill = colHover
		if primary {
			fill = color.RGBA{0xff, 0x5c, 0x52, 0xff}
		}
	}
	if !enabled {
		fill = color.RGBA{0x24, 0x25, 0x29, 0xff}
		border = color.RGBA{0x38, 0x39, 0x3e, 0xff}
		text = color.RGBA{0x77, 0x78, 0x7e, 0xff}
	}
	fillRoundRect(dst, r, e.sdp(8), fill)
	drawRoundRectOutline(dst, r, e.sdp(8), border)
	fs := e.sdp(14)
	tw := textWidthSize(label, fs)
	x := r.Min.X + (r.Dx()-tw)/2
	if x < r.Min.X+e.sdp(4) {
		label = truncateText(label, fs, r.Dx()-e.sdp(8))
		tw = textWidthSize(label, fs)
		x = r.Min.X + (r.Dx()-tw)/2
	}
	drawText(dst, label, image.Pt(x, r.Min.Y+r.Dy()/2+fs/3), text, fs)
}

func (e *wlEditor) settingsButtonAt(p image.Point) (int, bool) {
	h, ok := e.settingsHitAt(p)
	return h.kind, ok
}

func ocrEngineVersion() string {
	v := C.TessVersion()
	if v == nil {
		return "unknown"
	}
	return C.GoString(v)
}

func ocrRuntimeLibs() (tesseract, leptonica string) {
	data, err := os.ReadFile("/proc/self/maps")
	if err != nil {
		return "", ""
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 6 {
			continue
		}
		path := fields[5]
		if strings.Contains(path, "libtesseract.so") && tesseract == "" {
			tesseract = path
		}
		if strings.Contains(path, "libleptonica.so") && leptonica == "" {
			leptonica = path
		}
	}
	return tesseract, leptonica
}

func ocrDoctorDiagnostics() {
	fmt.Println("\nText recognition (OCR):")
	fmt.Printf("  engine           : Tesseract %s\n", ocrEngineVersion())
	tess, lept := ocrRuntimeLibs()
	if tess == "" {
		tess = "not loaded"
	}
	if lept == "" {
		lept = "not loaded"
	}
	fmt.Printf("  library          : %s\n", tess)
	fmt.Printf("  leptonica        : %s\n", lept)
	dir := ocrTessdataDir()
	if dir == "" {
		dir = "unavailable"
	}
	fmt.Printf("  tessdata         : %s\n", dir)

	cfg := normalizeOCRConfig(loadEditorSettings().OCR)
	fmt.Printf("  enabled          : %v\n", cfg.Enabled)
	if len(cfg.Languages) == 0 {
		fmt.Printf("  languages        : (none selected)\n")
	} else {
		fmt.Printf("  languages        : %s\n", strings.Join(cfg.Languages, ", "))
	}
	installed, damaged := 0, 0
	for _, info := range ocrLanguageCatalog {
		st, err := os.Lstat(ocrModelPath(dir, info.Code))
		switch {
		case err != nil:
		case st.Mode().IsRegular() && st.Size() == info.Size:
			installed++
		default:
			damaged++
		}
	}
	fmt.Printf("  catalog          : %d languages, %d installed, %d damaged\n", len(ocrLanguageCatalog), installed, damaged)
	for _, code := range cfg.Languages {
		info, ok := ocrLanguageByCode(code)
		if !ok {
			fmt.Printf("  ✗ %-8s unsupported language code\n", code)
			continue
		}
		if err := verifyOCRModelFile(dir, code); err != nil {
			fmt.Printf("  ✗ %-8s %-8s not usable: %v\n", info.Code, info.Name, err)
		} else {
			fmt.Printf("  ✓ %-8s %-8s verified (%s)\n", info.Code, info.Name, humanBytes(int(info.Size)))
		}
	}
	switch {
	case !cfg.Enabled:
		fmt.Println("  result           : OCR is disabled in Settings")
	case len(cfg.Languages) == 0:
		fmt.Println("  result           : no recognition language is selected")
	default:
		missing := missingOCRLanguages(dir, cfg.Languages)
		if len(missing) > 0 {
			fmt.Printf("  result           : unavailable — install %s\n", strings.Join(missing, ", "))
		} else {
			fmt.Println("  result           : configured languages are installed; recognition is local")
		}
	}
}

func (e *wlEditor) moveSettingsLanguage(delta int) {
	list := e.settingsFilteredLanguages()
	if len(list) == 0 {
		return
	}
	e.settingsFocus = 0
	e.settingsLanguageIndex = clampInt(e.settingsLanguageIndex+delta, 0, len(list)-1)
	visible := max(1, e.settingsVisibleLangCount(e.settingsLayout()))
	if e.settingsLanguageIndex < e.settingsLangScroll {
		e.settingsLangScroll = e.settingsLanguageIndex
	}
	if e.settingsLanguageIndex >= e.settingsLangScroll+visible {
		e.settingsLangScroll = e.settingsLanguageIndex - visible + 1
	}
	e.composeUI()
	e.flush()
}
