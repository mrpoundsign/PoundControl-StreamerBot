package streamerbot

import "encoding/base64"

func svgDataURI(svg string) string {
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(svg))
}

var (
	iconPlugin = svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64" fill="none"><rect width="64" height="64" rx="14" fill="#0A0A0C"/><rect x="14" y="18" width="36" height="30" rx="9" fill="#18181B" stroke="#38BDF8" stroke-width="3"/><line x1="32" y1="10" x2="32" y2="18" stroke="#38BDF8" stroke-width="3" stroke-linecap="round"/><circle cx="32" cy="9" r="3.5" fill="#F59E0B"/><circle cx="25" cy="31" r="3.5" fill="#38BDF8"/><circle cx="39" cy="31" r="3.5" fill="#38BDF8"/><path d="M24 40h16" stroke="#F59E0B" stroke-width="3" stroke-linecap="round"/></svg>`)

	iconDoAction = svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="#38BDF8" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polygon points="6 4 20 12 6 20 6 4" fill="#38BDF8" fill-opacity="0.2"/></svg>`)

	iconCodeTrigger = svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="#F59E0B" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/><line x1="14" y1="4" x2="10" y2="20"/></svg>`)

	iconGlobalVar = svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="#22C55E" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 4H6a2 2 0 0 0-2 2v4a2 2 0 0 1-2 2 2 2 0 0 1 2 2v4a2 2 0 0 0 2 2h2"/><path d="M16 4h2a2 2 0 0 1 2 2v4a2 2 0 0 0 2 2 2 2 0 0 0-2 2v4a2 2 0 0 1-2 2h-2"/><circle cx="12" cy="12" r="2" fill="#22C55E"/></svg>`)

	iconActiveViewers = svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="#38BDF8" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M17 21v-2a4 4 0 0 0-4-4H5a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M23 21v-2a4 4 0 0 0-3-3.87"/><path d="M16 3.13a4 4 0 0 1 0 7.75"/></svg>`)

	iconCustomRequest = svgDataURI(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="#A855F7" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="4 17 10 11 4 5"/><line x1="12" y1="19" x2="20" y2="19"/></svg>`)
)
