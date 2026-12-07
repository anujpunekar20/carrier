package scraper

import (
	"testing"

	"go.akshayshah.org/attest"
)

func TestClassify(t *testing.T) {
	t.Run("IsTechRole", func(t *testing.T) {
		cases := map[string]bool{
			"Senior Software Engineer": true, "Data Engineer": true, "Engineering Manager, Payments": true,
			"ML Researcher": true, "AI Engineer": true, "iOS Developer": true, "Site Reliability Engineer (SRE)": true,
			"Security Engineer": true, "Full-Stack Developer": true, "DevOps Engineer": true,
			"Sales Engineer": false, "Solutions Engineer": false, "Customer Support Engineer": false,
			"Account Executive": false, "Technical Recruiter": false, "Email Marketing Manager": false,
			"Maintenance Technician": false, "": false,
			"Supply Chain Delivery Manager, Data Center Power & Cooling OFE": false, "Sr. MarTech Platform Strategist, Integrated Programs": false,
			"Manager, Field Engineering (Greater China)": false, "Docs Lead, Platform": false,
			"Community Engagement Manager, Data Centers (Ohio)": false, "Director, Infrastructure Lease Accounting": false,
			"AI Outcomes Manager": false, "Security Risk & Compliance Lead": false,
			"Commercial Legal Specialist, Technical AI Implementation": false,
			// leaks seen from aggregators
			"VP Creative": false, "Business Development Executive": false, "Peer Specialist Maternal Health": false,
			"On-site": false, "Communications Manager": false,
		}
		for title, want := range cases {
			attest.Equal(t, IsTechRole(title), want, attest.Sprintf("%q", title))
		}
	})

	t.Run("IsSenior", func(t *testing.T) {
		cases := map[string]bool{
			"Senior Data Engineer": true, "Sr. Backend Engineer": true, "Staff Engineer": true,
			"Principal ML Engineer": true, "Tech Lead, Payments": true, "Engineering Manager": true,
			"Head of Platform": true, "Solutions Architect": true,
			"Software Engineer": false, "Backend Engineer II": false, "Leading AI Engineer": false,
			"Data Engineer (New Grad)": false,
		}
		for title, want := range cases {
			attest.Equal(t, IsSenior(title), want, attest.Sprintf("%q", title))
		}
	})

	t.Run("Region", func(t *testing.T) {
		cases := map[string]string{
			"Bengaluru, India": "india", "Remote, India": "india", "Gurugram": "india",
			"Remote (Worldwide)": "remote", "Anywhere": "remote", "Remote": "remote",
			"Remote - US": "", "Remote (EU only)": "", "Remote, United States": "", "Remote - Canada": "",
			"Australia": "", "San Francisco, CA": "", "": "",
			"Remote, Global": "remote", "Remote - APAC": "remote", "Fully Remote": "remote",
			"Remote - Brazil": "", "Remote - Poland": "", "Remote (California, Washington, and Oregon Only)": "",
			"San Francisco Bay Area or Remote (West Coast)": "", "Remote-Friendly | San Francisco, CA": "",
		}
		for loc, want := range cases {
			attest.Equal(t, Region(&loc), want, attest.Sprintf("%q", loc))
		}
		attest.Equal(t, Region(nil), "")
	})
}
