package scraper

import "regexp"

var (
	nonTechTitle = regexp.MustCompile(`(?i)\b(sales|solutions|account\w*|recruit\w*|marketing|customer|support|supply chain|martech|strategist|field engineering|docs|data cent(er|re)s?|legal|community|compliance|grc|outcomes)\b`)
	techTitle    = regexp.MustCompile(`(?i)\b(engineer\w*|developer|software|sre|devops|data|machine learning|ml|ai|security|infrastructure|platform|front-?end|back-?end|full-?stack|mobile|ios|android|qa)\b`)

	seniorTitle = regexp.MustCompile(`(?i)\b(senior|sr\.?|staff|principal|lead|manager|director|head|vp|vice president|chief|architect)\b`)

	indiaLocation = regexp.MustCompile(`(?i)\b(india|bengaluru|bangalore|hyderabad|pune|mumbai|delhi|gurgaon|gurugram|noida|chennai|kolkata)\b`)
	// remoteOnly is a whitelist: the whole location must be remote words. A blacklist of
	// regions leaked ("Remote - Brazil", "Remote (California only)").
	remoteOnly = regexp.MustCompile(`(?i)^[\W_]*((fully|100%)\W*)?(remote|anywhere|worldwide|global|globally|apac|asia)([\W_]+(remote|anywhere|worldwide|global|globally|apac|asia|first|friendly|only|ok))*[\W_]*$`)
)

// IsTechRole reports whether a job title looks like an engineering/data/ML role.
func IsTechRole(title string) bool {
	return !nonTechTitle.MatchString(title) && techTitle.MatchString(title)
}

// IsSenior reports whether a title targets senior, staff+ or management levels.
func IsSenior(title string) bool { return seniorTitle.MatchString(title) }

// Region buckets a location: "india", "remote" (open to anyone), or "".
// ponytail: keyword lists; a location parser/geocoder if these misclassify too often.
func Region(location *string) string {
	if location == nil {
		return ""
	}
	l := *location
	switch {
	case indiaLocation.MatchString(l):
		return "india"
	case remoteOnly.MatchString(l):
		return "remote"
	}
	return ""
}
