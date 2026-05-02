package random

import (
	"crypto/rand"
	"encoding/hex"
	"math/big"
	"strings"
)

const (
	lowerAlpha = "abcdefghijklmnopqrstuvwxyz"
	upperAlpha = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digits     = "0123456789"
	special    = "!@#$%^&*"
)

// adjectives / nouns mirror the Moby random-name list (subset).
var adjectives = []string{
	"admiring", "adoring", "agitated", "amazing", "angry", "awesome",
	"blissful", "bold", "brave", "busy", "charming", "clever", "cool",
	"dazzling", "determined", "dreamy", "eager", "ecstatic", "elastic",
	"elegant", "eloquent", "epic", "fervent", "festive", "focused",
	"friendly", "funny", "gallant", "gifted", "goofy", "gracious",
	"happy", "hardcore", "hopeful", "hungry", "inspiring", "jovial",
	"keen", "kind", "laughing", "loving", "lucid", "magical", "modest",
	"musing", "mystifying", "nifty", "nostalgic", "objective", "optimistic",
	"peaceful", "pensive", "practical", "quirky", "relaxed", "reverent",
	"romantic", "serene", "sharp", "silly", "sleepy", "stoic", "sweet",
	"tender", "trusting", "vibrant", "vigilant", "vigorous", "wizardly",
	"wonderful", "xenodochial", "youthful", "zealous", "zen",
}

var nouns = []string{
	"albattani", "allen", "almeida", "antonelli", "aryabhata", "austin",
	"babbage", "banach", "bardeen", "bartik", "bassi", "bell", "benz",
	"bhaskara", "blackwell", "bohr", "booth", "borg", "bose", "boyd",
	"brahmagupta", "brattain", "cannon", "carver", "cerf", "chandrasekhar",
	"chatelet", "chebyshev", "cori", "cray", "curie", "darwin", "davinci",
	"dhawan", "diffie", "dijkstra", "dirac", "dubinsky", "easley", "edison",
	"einstein", "elion", "ellis", "engelbart", "euclid", "euler", "faraday",
	"fermat", "fermi", "feynman", "franklin", "gagarin", "galileo", "galois",
	"goodall", "greider", "hamilton", "hawking", "hellman", "hopper",
	"hypatia", "jackson", "jemison", "jennings", "johnson", "joliot",
	"jones", "kalam", "kepler", "knuth", "lamarr", "lamport", "leakey",
	"leavitt", "liskov", "lovelace", "lumiere", "mccarthy", "mcclintock",
	"meitner", "mirzakhani", "montalcini", "morse", "napier", "newton",
	"nightingale", "noether", "northcutt", "noyce", "panini", "pare",
	"pascal", "pasteur", "payne", "perlman", "pike", "poincare",
	"poitras", "ramanujan", "ride", "ritchie", "robinson", "roentgen",
	"rubin", "saha", "sammet", "sanderson", "shamir", "shannon",
	"shaw", "shirley", "shockley", "shtern", "sinoussi", "stallman",
	"stonebraker", "sutherland", "swartz", "swirles", "taussig", "tesla",
	"tharp", "thompson", "torvalds", "tu", "turing", "varahamihira",
	"vaughan", "villani", "visvesvaraya", "volhard", "wescoff", "wilbur",
	"wiles", "williams", "williamson", "wilson", "wing", "wozniak",
	"wright", "wu", "yalow", "yonath", "zhukovsky",
}

// String returns a hex-encoded random string of n bytes.
func String(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// RandomString returns a random alphanumeric string of length n.
// If includeSpecial is true, special characters are included.
func RandomString(n int, includeSpecial bool) string {
	charset := lowerAlpha + upperAlpha + digits
	if includeSpecial {
		charset += special
	}
	return randomFromCharset(n, charset)
}

// Name generates a random human-friendly name like "adjective_noun".
// config is accepted for API compatibility but ignored.
func Name(_ interface{}) string {
	adj := adjectives[randIntn(len(adjectives))]
	noun := nouns[randIntn(len(nouns))]
	return strings.Join([]string{adj, noun}, "_")
}

func randomFromCharset(n int, charset string) string {
	b := make([]byte, n)
	for i := range b {
		b[i] = charset[randIntn(len(charset))]
	}
	return string(b)
}

func randIntn(n int) int {
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}
