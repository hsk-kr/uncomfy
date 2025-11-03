package main

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/go-rod/rod"
	"github.com/rivo/tview"
)

const (
	BACKSPACE = 127
	ESC       = 0
)

type InputMode int

const (
	MODE_COMMAND InputMode = iota
	MODE_SEARCH
	MODE_CLICK
)

type ScreenElement struct {
	Index    int
	NodeName string
	Text     string
	Element  *rod.Element
}

type Screen struct {
	ScreenElements          []ScreenElement
	FilteredScreenElements  []ScreenElement
	DisplayedScreenElements []ScreenElement
	SearchKeyword           string
	ListPageNumber          int
	ElementCountPerPage     int
	App                     *tview.Application
	List                    *tview.List
	TopLabel                *tview.TextView
	Mode                    InputMode
	Browser                 *rod.Browser
	CurrentPage             *rod.Page
	LastListPageNumber      int
}

func (s *Screen) Filter() {
	filteredScreenElements := []ScreenElement{}

	for _, element := range s.ScreenElements {

		searchKeywordAsIndex, err := strconv.Atoi(s.SearchKeyword)
		if err != nil || searchKeywordAsIndex < 0 {
			searchKeywordAsIndex = -1
		}

		if strings.Contains(strings.ToLower(element.NodeName), strings.ToLower(s.SearchKeyword)) ||
			strings.Contains(strings.ToLower(element.Text), strings.ToLower(s.SearchKeyword)) ||
			(searchKeywordAsIndex != -1 && element.Index == searchKeywordAsIndex) {
			filteredScreenElements = append(filteredScreenElements, element)
		}
	}

	s.FilteredScreenElements = filteredScreenElements
	s.LastListPageNumber = (len(filteredScreenElements)-1)/s.ElementCountPerPage + 1

	if s.ListPageNumber > s.LastListPageNumber {
		s.ListPageNumber = s.LastListPageNumber
	}
}

func (s *Screen) Update(draw bool) {
	startIndex := s.ElementCountPerPage * (s.ListPageNumber - 1)
	endIndex := startIndex + s.ElementCountPerPage - 1
	selectKey := 'a'

	s.List.Clear()

	displayedScreenElements := []ScreenElement{}

	for i := startIndex; i <= endIndex && i < len(s.FilteredScreenElements); i++ {
		screenElement := s.FilteredScreenElements[i]
		displayedScreenElements = append(displayedScreenElements, screenElement)
		text := "No Text"

		if len(screenElement.Text) > 0 {
			textLength := int(math.Min(float64(len(screenElement.Text)), 20))
			text = screenElement.Text[:textLength]
		}

		s.List.AddItem(
			fmt.Sprintf("%d.%s", screenElement.Index, screenElement.NodeName),
			text,
			selectKey,
			nil,
		)

		selectKey += 1
	}

	switch s.Mode {
	case MODE_COMMAND:
		s.TopLabel.SetText(fmt.Sprintf("Page: %d/%d", s.ListPageNumber, s.LastListPageNumber))
	case MODE_CLICK:
		s.TopLabel.SetText("Click")
	case MODE_SEARCH:
		s.TopLabel.SetText(fmt.Sprintf("Search Keyword:[%s]", s.SearchKeyword))
	}

	s.DisplayedScreenElements = displayedScreenElements

	if draw {
		s.App.Draw()
	}
}

func (s *Screen) UpdateNodeList() {

	elements := s.CurrentPage.MustElements("*")

	ignoreNodeNames := []string{"SCRIPT", "LINK", "STYLE", "HEAD"}
	screenElements := make([]ScreenElement, 0)

	for i, element := range elements {
		nodeName := element.MustDescribe().NodeName
		text := element.MustText()

		if slices.Contains(ignoreNodeNames, nodeName) {
			continue
		}

		screenElements = append(screenElements, ScreenElement{Index: i, NodeName: nodeName, Text: text, Element: element})
	}

	s.ScreenElements = screenElements
}

func (s *Screen) Render() {
	s.UpdateNodeList()

	s.TopLabel = tview.NewTextView().
		SetText("")
	s.List = tview.NewList().
		SetSelectedTextColor(tcell.ColorWhite).
		SetSelectedBackgroundColor(tcell.ColorDefault)

	content := tview.NewFlex().
		SetDirection(tview.FlexRow).
		AddItem(s.TopLabel, 1, 0, false).
		AddItem(s.List, 0, 1, false)

	root := tview.NewFrame(content).
		SetBorders(0, 0, 1, 1, 2, 2).
		AddText("Uncomfy", true, tview.AlignCenter, tcell.ColorGold)

	s.Filter()
	s.Update(false)

	if err := s.App.SetRoot(root, true).Run(); err != nil {
		panic(err)
	}

}

func main() {
	browser := rod.New().MustConnect()
	page := browser.MustPage("https://upscope.com")
	page.MustWaitStable()

	app := tview.NewApplication()
	screen := Screen{SearchKeyword: "", ListPageNumber: 1, ElementCountPerPage: 10, App: app, Mode: MODE_COMMAND, Browser: browser, CurrentPage: page}

	app.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		r := event.Rune()

		switch screen.Mode {
		case MODE_COMMAND:
			switch r {
			case ESC:
				os.Exit(0)
			case 's', 'S':
				screen.Mode = MODE_SEARCH
			case 'c', 'C':
				screen.Mode = MODE_CLICK
			case 'h', 'H':
				if screen.ListPageNumber > 0 {
					screen.ListPageNumber -= 1
				}
			case 'l', 'L':
				if screen.ListPageNumber < screen.LastListPageNumber {
					screen.ListPageNumber += 1
				}
			}
		case MODE_SEARCH:
			switch r {
			case ESC:
				screen.Mode = MODE_COMMAND
			case BACKSPACE:
				if len(screen.SearchKeyword) > 0 {
					screen.SearchKeyword = screen.SearchKeyword[:len(screen.SearchKeyword)-1]
				}
			default:
				screen.SearchKeyword += string(r)
			}
		case MODE_CLICK:
			switch r {
			case ESC:
				screen.Mode = MODE_COMMAND
			default:
				if r >= 'a' && r < 'a'+10 {
					listItemIndex := int(r - 'a')
					if listItemIndex >= len(screen.DisplayedScreenElements) {
						break
					}

					// TODO: it does not work occasionally
					go screen.DisplayedScreenElements[listItemIndex].Element.MustClick()
					screen.CurrentPage.MustWaitStable()
					screen.UpdateNodeList()
					screen.Mode = MODE_COMMAND
				}
			}
		}

		go func() {
			screen.Filter()
			screen.Update(true)
		}()

		return event
	})

	screen.Render()
}
