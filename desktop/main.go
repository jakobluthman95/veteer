// Command desktop is Dogumentor's desktop app: a Wails window over the same docs
// folder, Notion state and share state as the Dogumentor CLI.
package main

import (
	"embed"
	"log"
	"net/http"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/jakobluthman95/dogumentor/internal/connect"
	"github.com/jakobluthman95/dogumentor/internal/docs"
	"github.com/jakobluthman95/dogumentor/internal/render"
	"github.com/jakobluthman95/dogumentor/internal/setup"
)

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	application.RegisterEvent[string](EventDocChanged)
	application.RegisterEvent[string](EventTreeChanged)
	application.RegisterEvent[string](EventStatusChanged)
	application.RegisterEvent[string](EventReviewChanged)
	application.RegisterEvent[string](EventUpdateChanged)
	application.RegisterEvent[string](EventBoardsChanged)
	application.RegisterEvent[string](EventBoardRequest)
	application.RegisterEvent[string](EventPRsChanged)
	application.RegisterEvent[string](EventPROpen)
	application.RegisterEvent[string](EventAgentReviewsChanged)
	application.RegisterEvent[string](EventAgentReviewOpen)
	application.RegisterEvent[string](EventPreviewInstall)
	application.RegisterEvent[string](EventTerminalQuit)
	application.RegisterEvent[string](EventTerminalChanged)
	application.RegisterEvent[string](EventTerminalOpen)
	application.RegisterEvent[string](EventTicketsChanged)
	application.RegisterEvent[string](EventTicketStarted)
	application.RegisterEvent[string](EventBrowserAgent)
	application.RegisterEvent[string](EventBrowserServer)
}

func main() {
	terminals := newTerminalService(os.Environ())
	useLoginShellPath()
	for _, note := range setup.MigrateConfig() {
		log.Println("dgm:", note)
	}
	if err := setup.LoadEnvFile(setup.ConfigEnvFile()); err != nil {
		log.Printf("dgm: reading %s: %v", setup.ConfigEnvFile(), err)
	}
	dir, err := docs.Dir()
	if err != nil {
		log.Fatal(err)
	}
	for _, note := range setup.MigrateDocsDir(dir) {
		log.Println("dgm:", note)
	}
	if err := setup.EnsureDocsDir(dir); err != nil {
		log.Fatal(err)
	}

	reviews := newReviewService(dir)
	boards := newBoardService(dir, reviews)
	reviews.boards = boards
	reviews.terminals = terminals
	terminals.dir = dir
	pages := newBrowserService(reviews)
	reviews.pages = pages
	prs := newPRService(reviews)
	reviews.prs = prs
	terminals.notify, terminals.askToNotify = prs.notifyTerminal, prs.askToNotify
	terminals.focused = func() bool { return reviews.win != nil && reviews.win.IsFocused() }

	mux := http.NewServeMux()
	mux.Handle(render.AssetPrefix, docAssets(dir))
	mux.Handle("/", application.AssetFileServerFS(assets))

	policy := application.ActivationPolicyRegular
	if inBackground {
		policy = application.ActivationPolicyProhibited
	}
	app := application.New(application.Options{
		Name:        "Dogumentor",
		Description: "Markdown docs viewer with Notion sync",
		Services: append([]application.Service{
			application.NewService(&DocsService{dir: dir}),
			application.NewService(&NotionService{dir: dir, plans: newPlans[pushPlan]()}),
			application.NewService(&ShareService{dir: dir, plans: newPlans[sharePlan]()}),
			application.NewService(&HistoryService{dir: dir}),
			application.NewService(reviews),
			application.NewService(boards),
			application.NewService(&CodeReviewService{dir: dir, reviews: reviews}),
			application.NewService(prs),
			application.NewService(&SetupService{dir: dir, terminals: terminals, plans: newPlans[*connect.Plan]()}),
			application.NewService(&watcher{dir: dir}),
			application.NewService(newUpdateService(terminals)),
			application.NewService(terminals),
			application.NewService(newTicketService(terminals, reviews.focus)),
			application.NewService(pages),
		}, debugServices...),
		ShouldQuit: terminals.mayQuit,
		Assets:     application.AssetOptions{Handler: mux, Middleware: ownPagesOnly},
		Mac: application.MacOptions{
			ActivationPolicy: policy,
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	reviews.win = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Dogumentor",
		Width:     1280,
		Height:    820,
		MinWidth:  720,
		MinHeight: 480,
		Hidden:    inBackground,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 40,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		URL: "/",
	})

	app.HandleStream("terminal", terminals.serve)
	reviews.win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !terminals.mayQuit() {
			e.Cancel()
		}
	})

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		keepRunningWhenHidden(reviews.win)
		if inBackground && debugShowBehind != nil {
			debugShowBehind(reviews.win)
		}
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
