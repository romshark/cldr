// Loads cldr, compiled to WebAssembly, and re-renders a demo through
// cldrRender whenever one of its data-k controls changes.
{
	const status = document.getElementById("status");
	const sections = [...document.querySelectorAll("[data-demo]")];
	const events = [
		"input",
		"change",
		"neo-select-change",
		"neo-buttongroup-change",
		"neo-textinput-select",
	];
	let render = null;
	// loud tells whether the status shows the loading, which a cached module skips.
	let loud = false;

	// The status shows only while the module downloads or once the playgrounds fail.
	const setStatus = (state, text) => {
		status.hidden = false;
		status.dataset.s = state;
		status.textContent = text;
	};

	const mb = (n) => (n / 1e6).toFixed(1);

	// The ledger can't read the Accept-Language header on a static page.
	const acceptLanguage = () => {
		const langs = navigator.languages?.length ? navigator.languages : [navigator.language];
		return langs
			.filter(Boolean)
			.slice(0, 9)
			.map((l, i) => (i === 0 ? l : `${l};q=${(1 - i / 10).toFixed(1)}`))
			.join(", ");
	};

	const valueOf = (el) => {
		const v = el.value;
		if (typeof v === "string") return v;
		if (v != null) return String(v);
		return el.getAttribute("value") ?? "";
	};

	const stateOf = (section) => {
		const s = {};
		for (const el of section.querySelectorAll("[data-k]")) s[el.dataset.k] = valueOf(el);
		if (section.dataset.demo === "ledger") s.prefer = acceptLanguage();
		return s;
	};

	const update = (section) => {
		const out = section.querySelector("[data-out]");
		out.innerHTML = render(section.dataset.demo, JSON.stringify(stateOf(section)));
		// A new result can move the sticky controls, and open morpheus lists
		// follow their field only on resize and scroll.
		if (section.matches(":focus-within")) dispatchEvent(new Event("resize"));
	};

	// Renders each section at most once a frame.
	const pending = new Set();
	let frame = 0;
	const schedule = (section) => {
		pending.add(section);
		if (!render || frame) return;
		frame = requestAnimationFrame(() => {
			frame = 0;
			for (const s of pending) update(s);
			pending.clear();
		});
	};

	const setValue = (el, v) => {
		el.setAttribute("value", v);
		try {
			el.value = v;
		} catch {
			// Components without a value setter read the attribute.
		}
	};

	// Start the Tags field, the date pickers and the zones at the language,
	// clock and zone of the visitor.
	{
		const tag = document.querySelector('[data-demo="tag"] [data-k="tag"]');
		if (tag && navigator.language) setValue(tag, navigator.language);
		const pad = (n) => String(n).padStart(2, "0");
		const now = new Date();
		const day = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
		const minute = `${day}T${pad(now.getHours())}:${pad(now.getMinutes())}`;
		const second = `${minute}:${pad(now.getSeconds())}`;
		for (const el of document.querySelectorAll('[data-k][type="datetime-local"]')) {
			setValue(el, el.getAttribute("step") === "1" ? second : minute);
		}
		const off = -now.getTimezoneOffset();
		const abs = Math.abs(off);
		const offset = `${off < 0 ? "-" : "+"}${pad(Math.floor(abs / 60))}:${pad(abs % 60)}`;
		const id = Intl.DateTimeFormat().resolvedOptions().timeZone;
		const zone = id && id !== "Etc/Unknown" ? id : offset;
		for (const el of document.querySelectorAll('[data-k="zone"]')) setValue(el, zone);
	}

	// Locale, region, unit and zone fields share datalists, which a server
	// would filter by the text typed.
	const filter = (el) => {
		const q = (el.query ?? valueOf(el)).trim().toLowerCase().replaceAll("_", "-");
		// morpheus hides the options that are chips already.
		const chips = new Set(el.values ?? []);
		for (const o of el.querySelectorAll("neo-option")) {
			const value = o.getAttribute("value") ?? "";
			const v = value.toLowerCase().replaceAll("_", "-");
			// Names, and parts of zone IDs such as Los in America/Los_Angeles, only
			// match after 2 letters, or "de" would offer "español de México".
			const words = o.textContent.toLowerCase().split(/[\s()（）/_]+/);
			const show =
				!chips.has(value) &&
				(!q || v.startsWith(q) || (q.length > 2 && words.some((w) => w.startsWith(q))));
			if (o.hidden === show) o.hidden = !show;
		}
	};

	for (const section of sections) {
		for (const type of events) {
			section.addEventListener(type, (e) => {
				// A chips field changes once a chip is in, not as you type.
				if (type === "input" && e.target.matches?.("[chips]")) return;
				schedule(section);
			});
		}
		section.addEventListener("input", (e) => {
			const el = e.target.closest?.("[data-filter]");
			if (el) filter(el);
		});
		section.addEventListener("click", (e) => {
			const b = e.target.closest?.("[data-preset]");
			if (!b) return;
			for (const [k, v] of Object.entries(JSON.parse(b.dataset.preset))) {
				const el = section.querySelector(`[data-k="${k}"]`);
				if (el) setValue(el, v);
			}
			schedule(section);
		});
	}

	// cached reports whether the HTTP cache holds url. Browsers that can't
	// tell report false.
	const cached = async (url) => {
		try {
			const res = await fetch(url, { cache: "only-if-cached", mode: "same-origin" });
			res.body?.cancel();
			return res.ok;
		} catch {
			return false;
		}
	};

	// GitHub Pages serves the gzip file as is, but another server may
	// decompress it on the way.
	const fetchModule = async (url) => {
		const res = await fetch(url);
		if (!res.ok) throw new Error(`${url}: ${res.status}`);
		const total = Number(res.headers.get("content-length")) || 0;
		const reader = res.body.getReader();
		const chunks = [];
		const start = performance.now();
		let got = 0;
		for (;;) {
			const { done, value } = await reader.read();
			if (done) break;
			chunks.push(value);
			got += value.byteLength;
			// After a deploy, a stale cached module downloads anew, which takes
			// longer than a cache read.
			loud ||= performance.now() - start > 1000;
			if (!loud) continue;
			setStatus("loading", total ? `Loading playgrounds: ${mb(got)} of ${mb(total)} MB` : `Loading playgrounds: ${mb(got)} MB`);
		}
		let blob = new Blob(chunks);
		const head = new Uint8Array(await blob.slice(0, 2).arrayBuffer());
		if (head[0] === 0x1f && head[1] === 0x8b) {
			blob = await new Response(blob.stream().pipeThrough(new DecompressionStream("gzip"))).blob();
		}
		return blob.arrayBuffer();
	};

	const boot = async () => {
		try {
			const url = "cldr.wasm.gz";
			loud = !(await cached(url));
			if (loud) setStatus("loading", "Loading playgrounds…");
			const bytes = await fetchModule(url);
			if (loud) setStatus("loading", "Starting playgrounds");
			const go = new Go();
			const ready = new Promise((resolve) => {
				globalThis.cldrReady = resolve;
			});
			const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
			go.run(instance).then(() => setStatus("error", "Playgrounds stopped. Reload the page."));
			await ready;
			render = globalThis.cldrRender;
			status.hidden = true;
			for (const s of sections) schedule(s);
		} catch (err) {
			console.error(err);
			setStatus("error", "Playgrounds failed to load. The results show the defaults.");
		}
	};

	if (typeof Go === "function" && typeof DecompressionStream === "function") {
		boot();
	} else {
		setStatus("error", "This browser can't run the playgrounds. The results show the defaults.");
	}
}

// Highlights the nav link of the last section whose top has passed the upper
// third of the window. The nav's neo-scroller keeps it in view.
{
	const links = [...document.querySelectorAll(".bar nav a[href^='#']")];
	const targets = links.map((a) => document.getElementById(a.hash.slice(1)));
	let current = null;
	let frame = 0;

	const update = () => {
		frame = 0;
		let i = -1;
		for (const [j, t] of targets.entries()) {
			if (t && t.getBoundingClientRect().top <= innerHeight / 3) i = j;
		}
		// Short last sections never scroll up to the line.
		const end = document.documentElement.scrollHeight - 2;
		if (i >= 0 && scrollY + innerHeight >= end) i = targets.length - 1;
		const next = links[i] ?? null;
		if (next === current) return;
		current?.removeAttribute("aria-current");
		current = next;
		current?.setAttribute("aria-current", "location");
	};
	const schedule = () => {
		if (!frame) frame = requestAnimationFrame(update);
	};
	addEventListener("scroll", schedule, { passive: true });
	addEventListener("resize", schedule);
	update();
}
