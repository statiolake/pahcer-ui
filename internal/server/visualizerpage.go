package server

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	"github.com/statiolake/vscode-pahcer-ui/internal/application"
)

var (
	localSource   = regexp.MustCompile(`src=["']\./([^"']+)["']`)
	atcoderSource = regexp.MustCompile(`src=["']//img\.atcoder\.jp/[^"']*/([^"'/]+)["']`)
	localImport   = regexp.MustCompile(`from\s+["']\./([^"']+\.js)["']`)
)

func resourceURL(name string) string { return "/visualizer-resource/" + url.PathEscape(name) }

// rewriteResources points the page at the cached resources; urlOf gives each
// resource's address.
func rewriteResources(html string, urlOf func(name string) string) string {
	html = localSource.ReplaceAllStringFunc(html, func(match string) string {
		return `src="` + urlOf(localSource.FindStringSubmatch(match)[1]) + `"`
	})
	html = atcoderSource.ReplaceAllStringFunc(html, func(match string) string {
		return `src="` + urlOf(atcoderSource.FindStringSubmatch(match)[1]) + `"`
	})
	return localImport.ReplaceAllStringFunc(html, func(match string) string {
		return `from "` + urlOf(localImport.FindStringSubmatch(match)[1]) + `"`
	})
}

// injectIntoHead adds our script. Visualizers assume a light page; the app's
// dark mode must not reach them. DevHub sets color-scheme on the page's root with
// a stronger selector, hence !important.
func injectIntoHead(html, script string) string {
	injection := "<style>:root { color-scheme: light !important; background: #fff; }</style>" + script
	if strings.Contains(html, "</head>") {
		return strings.Replace(html, "</head>", injection+"</head>", 1)
	}
	if strings.Contains(html, "<body>") {
		return strings.Replace(html, "<body>", "<body>"+injection, 1)
	}
	return injection + html
}

// buildVisualizerPage injects the case, so the page shows it without the user
// pasting anything.
func buildVisualizerPage(html string, seed int, data application.VisualizerCase, zoom float64) (string, error) {
	// json.Marshal escapes <, > and &, so the values cannot close the script.
	script := showCaseScript + injectedScript
	for placeholder, value := range map[string]any{"__SEED__": seed, "__INPUT__": data.Input, "__OUTPUT__": data.Output, "__ZOOM__": zoom} {
		encoded, err := json.Marshal(value)
		if err != nil {
			return "", err
		}
		script = strings.Replace(script, placeholder, string(encoded), 1)
	}
	return injectIntoHead(rewriteResources(html, resourceURL), "<script>"+script+"</script>"), nil
}

// showCaseScript fills in the fields AtCoder's visualizers all have.
const showCaseScript = `
function updateTestCaseData(nextSeed, nextInput, nextOutput) {
  window.PAHCER_SEED = nextSeed;
  window.PAHCER_INPUT = nextInput;
  window.PAHCER_OUTPUT = nextOutput;
  const seedInput = document.getElementById('seed');
  const inputTextarea = document.getElementById('input');
  const outputTextarea = document.getElementById('output');
  if (seedInput) {
    seedInput.value = String(nextSeed);
    seedInput.dispatchEvent(new Event('input', { bubbles: true }));
  }
  if (inputTextarea) {
    inputTextarea.value = nextInput || '';
    inputTextarea.dispatchEvent(new Event('input', { bubbles: true }));
  }
  if (outputTextarea) {
    outputTextarea.value = nextOutput || '';
    outputTextarea.dispatchEvent(new Event('input', { bubbles: true }));
  }
}
`

const injectedScript = `
window.PAHCER_SEED = __SEED__;
window.PAHCER_INPUT = __INPUT__;
window.PAHCER_OUTPUT = __OUTPUT__;
async function loadTestCaseData(message) {
  const query = new URLSearchParams({
    seed: String(message.seed),
    executionId: message.executionId
  });
  const response = await fetch('/api/visualizer/data?' + query.toString());
  if (!response.ok) {
    throw new Error('Failed to load visualizer case data');
  }
  const data = await response.json();
  updateTestCaseData(data.seed, data.input, data.output);
}
window.addEventListener('message', (event) => {
  if (event.source !== window.parent || event.data?.type !== 'pahcer:updateTestCase') {
    return;
  }
  void loadTestCaseData(event.data).catch((error) => {
    console.error('[pahcer] Failed to update the visualizer test case', error);
  });
});
window.addEventListener('DOMContentLoaded', () => {
  updateTestCaseData(window.PAHCER_SEED, window.PAHCER_INPUT, window.PAHCER_OUTPUT);
  let zoomLevel = __ZOOM__;
  const controls = document.createElement('div');
  controls.id = 'pahcer-zoom-controls';
  controls.style.cssText = 'position:fixed;top:10px;right:10px;z-index:10000;background:rgba(30,30,30,.85);color:white;padding:6px;border-radius:4px;font-family:sans-serif;display:flex;gap:4px;align-items:center;box-sizing:border-box';
  const display = document.createElement('span');
  display.style.cssText = 'min-width:44px;text-align:center;font-size:12px;box-sizing:border-box';
  const contentWrapper = document.createElement('div');
  contentWrapper.id = 'pahcer-content-wrapper';
  contentWrapper.style.transformOrigin = 'top left';
  const apply = () => {
    contentWrapper.style.transform = 'scale(' + zoomLevel + ')';
    contentWrapper.style.width = (100 / zoomLevel) + '%';
    display.textContent = Math.round(zoomLevel * 100) + '%';
    fetch('/api/preferences', {
      method: 'PATCH',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify({ visualizerZoomLevel: zoomLevel })
    }).catch((error) => {
      console.error('[pahcer] Failed to save the visualizer zoom level', error);
    });
  };
  for (const item of [['-', -0.1], ['+', 0.1], ['↺', 0]]) {
    const button = document.createElement('button');
    button.textContent = item[0];
    button.style.cssText = 'height:24px;border:0;border-radius:3px;background:#4d4d4d;color:white;padding:2px 8px';
    button.onclick = () => {
      zoomLevel = item[1] === 0 ? 1 : Math.min(3, Math.max(0.5, zoomLevel + item[1]));
      apply();
    };
    controls.appendChild(button);
    if (item[0] === '-') controls.appendChild(display);
  }
  document.body.appendChild(controls);
  for (const child of Array.from(document.body.children)) {
    if (child !== controls) {
      contentWrapper.appendChild(child);
    }
  }
  document.body.insertBefore(contentWrapper, controls);
  apply();
});
`

// embeddedScript は DevHub の枠の中で動く。ケースと拡大率は DevHub から届き、
// 操作は枠の外の画面が持つので、ここには何も描かない。
const embeddedScript = showCaseScript + `
let shownCase;
let zoom = 1;
function applyZoom() {
  if (document.body) document.body.style.zoom = String(zoom);
}
devhub.onMessage((message) => {
  if (message.type === 'zoom') {
    zoom = message.zoom;
    applyZoom();
    return;
  }
  if (message.type !== 'case') return;
  shownCase = message;
  updateTestCaseData(message.seed, message.input, message.output);
});
window.addEventListener('DOMContentLoaded', () => {
  applyZoom();
  if (shownCase) updateTestCaseData(shownCase.seed, shownCase.input, shownCase.output);
});
`
