package youtube

import "strings"

// Restrict extraction to the current video's information column and description
// panel. Recommended videos and playlist entries can contain similar fields.
type watchPageData struct {
	CurrentVideoEndpoint struct{ WatchEndpoint struct{ VideoID string } }
	Contents             struct {
		TwoColumnWatchNextResults struct {
			Results struct {
				Results struct{ Contents []watchInfo }
			}
		}
	}
	EngagementPanels []struct {
		EngagementPanelSectionListRenderer struct {
			TargetID string
			Content  struct {
				StructuredDescriptionContentRenderer struct {
					Items []struct {
						ExpandableVideoDescriptionBodyRenderer struct {
							AttributedDescriptionBodyText struct{ Content string }
							DescriptionBodyText           watchRuns
						}
					}
				}
			}
		}
	}
}

type watchInfo struct {
	VideoPrimaryInfoRenderer   struct{ Title watchRuns }
	VideoSecondaryInfoRenderer struct {
		AttributedDescription struct{ Content string }
		Description           watchRuns
	}
}

type watchRuns struct {
	SimpleText string
	Runs       []struct{ Text string }
}

func (r watchRuns) text() string {
	if r.SimpleText != "" {
		return r.SimpleText
	}
	var out strings.Builder
	for _, run := range r.Runs {
		out.WriteString(run.Text)
	}
	return out.String()
}

func watchPageText(body []byte, id string) (title, description string) {
	var page watchPageData
	if assignedJSON(body, "ytInitialData", &page) != nil {
		return "", ""
	}
	if target := page.CurrentVideoEndpoint.WatchEndpoint.VideoID; target != "" && target != id {
		return "", ""
	}
	for _, item := range page.Contents.TwoColumnWatchNextResults.Results.Results.Contents {
		if text := item.VideoPrimaryInfoRenderer.Title.text(); strings.TrimSpace(text) != "" {
			title = text
		}
		info := item.VideoSecondaryInfoRenderer
		if text := info.AttributedDescription.Content; strings.TrimSpace(text) != "" {
			description = text
		} else if text := info.Description.text(); description == "" && strings.TrimSpace(text) != "" {
			description = text
		}
	}
	if description != "" {
		return title, description
	}
	for _, panel := range page.EngagementPanels {
		p := panel.EngagementPanelSectionListRenderer
		if p.TargetID != "" && p.TargetID != "engagement-panel-structured-description" {
			continue
		}
		for _, item := range p.Content.StructuredDescriptionContentRenderer.Items {
			b := item.ExpandableVideoDescriptionBodyRenderer
			if text := b.AttributedDescriptionBodyText.Content; strings.TrimSpace(text) != "" {
				return title, text
			}
			if text := b.DescriptionBodyText.text(); strings.TrimSpace(text) != "" {
				return title, text
			}
		}
	}
	return title, ""
}
