if (location.pathname === "/manage") {
  const el = id => document.getElementById(id);
  el("manage").hidden = false;
  const keyRequired = document.documentElement.hasAttribute("data-key-required");
  const headers = {};
  if (keyRequired) {
    const fragment = location.hash.slice(1);
    if (/^[a-f0-9]{64}$/.test(fragment)) localStorage.setItem("multicaOperator", fragment);
    const key = localStorage.getItem("multicaOperator");
    if (key) headers.Authorization = "Bearer " + key;
  }
  if (location.hash) history.replaceState(null, "", "/manage");
  let busy = false;
  const remote = document.documentElement.hasAttribute("data-remote");
  const secure = location.protocol === "https:";
  let expiry, poll, loginID = 0;
  let signingIn = false;
  const post = async (path, body) => request(path, {
    method:"POST", headers:{"Content-Type":"application/json"}, body:JSON.stringify(body)
  });
  const protectedButtons = document.querySelectorAll("button[data-action], #boot");
  function refreshControls() {
    const unlocked = !!headers["X-Management-Session"];
    el("unlock").hidden = unlocked || !secure;
    el("lock").hidden = !unlocked;
    el("providers").hidden = !unlocked;
    el("agents").hidden = !unlocked;
    el("agents").querySelectorAll("button,input,select").forEach(b => b.disabled = busy || signingIn);
    el("providerButtons").querySelectorAll("button").forEach(b => b.disabled = busy);
    for (const b of protectedButtons) {
      const readOnly = ["status","check"].includes(b.dataset.action);
      b.disabled = busy || (!readOnly && (signingIn || (remote && !unlocked)));
    }
  }
  function endLogin(message) {
    clearTimeout(poll);
    loginID++;
    signingIn = false;
    el("signInLink").removeAttribute("href");
    el("signInLink").hidden = true;
    el("copyCode").hidden = true;
    el("copyCode").textContent = "Copy code";
    el("code").value = el("device").textContent = "";
    el("loginStatus").textContent = message;
    el("challenge").hidden = el("codeForm").hidden = true;
    el("providerButtons").hidden = false;
    refreshControls();
  }
  function lock() {
    clearTimeout(expiry);
    post("/api/lock", {}).catch(() => {});
    delete headers["X-Management-Session"];
    el("agentForm").reset();
    el("agentProvider").value = "anthropic";
    el("agentHarness").value = "opencode";
    el("agentWorker").value = "";
    agentProviderChanged();
    el("agentStatus").textContent = el("workerStatus").textContent = "";
    endLogin("");
    el("notice").textContent = "Management locked.";
  }
  el("lock").onclick = lock;
  el("copyCode").onclick = async () => {
    const code = el("device").textContent;
    if (!code) return;
    try {
      await navigator.clipboard.writeText(code);
      if (el("device").textContent === code) el("copyCode").textContent = "Copied";
    } catch {
      if (el("device").textContent !== code) return;
      window.getSelection().selectAllChildren(el("device"));
      el("loginStatus").textContent = "Use your browser’s Copy command to copy the selected code.";
    }
  };
  el("unlock").onsubmit = async e => {
    e.preventDefault();
    const password = el("password").value;
    el("password").value = "";
    try {
      const response = await post("/api/unlock", {password});
      headers["X-Management-Session"] = (await response.json()).session;
      clearTimeout(expiry);
      expiry = setTimeout(lock, 15 * 60 * 1000);
      el("notice").textContent = "Management unlocked for this tab. Reloading locks it again.";
      refreshControls();
    } catch (err) { el("notice").textContent = err.message; }
  };
  async function provider(action, name, code) {
    clearTimeout(poll);
    const id = ++loginID;
    signingIn = true;
    el("providerButtons").hidden = true;
    el("challenge").hidden = false;
    if (action === "start") el("loginStatus").textContent = "Getting the sign-in link…";
    refreshControls();
    try {
      const response = await post("/api/provider", {action,provider:name,code});
      if (id !== loginID) return;
      if (action === "cancel") return endLogin("Sign-in cancelled.");
      const data = await response.json();
      if (id !== loginID) return;
      if (data.state === "complete") return endLogin("Login saved for both workers. Run a small task to verify access.");
      if (data.state === "failed") return endLogin("Sign-in failed or timed out. Try again or use Connect-Guest.ps1 on Windows.");
      // Replacing the same text node on every poll clears the user's selection.
      if (data.state === "waiting" && el("signInLink").hidden) {
        el("signInLink").href = data.url;
        el("signInLink").hidden = false;
        el("device").textContent = data.code || "";
        el("copyCode").hidden = !data.code;
        el("codeForm").hidden = !!data.code;
        el("loginStatus").textContent = data.code ? "Enter this code on the provider page." : "Sign in, then paste the code here.";
      } else if (data.state === "finishing") {
        el("signInLink").hidden = el("codeForm").hidden = true;
        el("loginStatus").textContent = "Waiting for the provider to confirm…";
      }
      poll = setTimeout(() => provider("poll"), 1500);
    } catch (err) {
      if (id === loginID) {
        if (action !== "cancel") await post("/api/provider", {action:"cancel"}).catch(() => {});
        endLogin(err.message);
      }
    }
  }
  document.querySelectorAll("[data-provider]").forEach(b => b.onclick = () => provider("start", b.dataset.provider));
  el("codeForm").onsubmit = e => {
    e.preventDefault();
    provider("submit", undefined, el("code").value.trim());
    el("code").value = "";
  };
  el("cancelLogin").onclick = () => provider("cancel");
  function agentProviderChanged() {
    const router = el("agentProvider").value === "openrouter";
    const custom = el("agentProvider").value === "custom";
    const opencode = el("agentHarness").value === "opencode";
    el("workerControls").hidden = !router && !custom;
    el("agentHarness").parentElement.hidden = el("agentWorker").parentElement.hidden = !custom;
    el("workerHelp").textContent = router ?
      "Start the OpenRouter worker first. Its agents share one container and use Claude Code." :
      "Create a worker or enter an existing name to start or stop it. Each name has its own container. The first OpenCode build may take several minutes. LAN access requires a separate Windows network rule.";
    el("agentEndpointLabel").hidden = !custom;
    el("agentEndpoint").required = custom;
    el("agentEndpoint").value = "";
    el("agentEndpoint").placeholder = opencode ? "https://server.example/v1" : "https://server.example";
    el("keyLabel").textContent = custom && opencode ? "API key (optional)" : "API key";
    el("agentKey").required = !(custom && opencode);
    el("agentModel").value = el("agentKey").value = "";
    el("agentKey").placeholder = custom ? (opencode ? "Leave blank for no authentication" : "Bearer token") : router ? "sk-or-…" : "sk-ant-…";
    el("agentModel").placeholder = custom ? "Exact ID from the server" : router ? "provider/model" : "claude-haiku-4-5";
    el("agentHelp").textContent = router ?
      "Use a text model with tool calling. Include the provider and any :free suffix." :
      custom ? (opencode ? "Enter the base before /chat/completions. OpenCode configures the model from this ID. Choose a model with streaming and tool support." :
        "Enter the base before /v1/messages. Claude Code requires a bearer token and HTTPS.") :
      "Uses the existing Claude container with a separate configuration. Runs spend Claude Platform credits.";
    el("workerStatus").textContent = el("agentStatus").textContent = "";
  }
  el("agentProvider").onchange = el("agentHarness").onchange = agentProviderChanged;
  el("agentWorker").oninput = () => { el("workerStatus").textContent = el("agentKey").value = ""; };
  el("agentEndpoint").oninput = () => { el("agentKey").value = ""; };
  async function manageAgent(operation) {
    if (busy || signingIn) return;
    const create = operation === "create";
    const status = el(create ? "agentStatus" : "workerStatus");
    const body = {action:operation,provider:el("agentProvider").value};
    let worker = "OpenRouter";
    if (body.provider === "custom") {
      if (!el("agentWorker").reportValidity()) return;
      body.worker = el("agentWorker").value;
      body.harness = el("agentHarness").value;
      worker = "extra-custom-" + body.worker;
      if (create) body.endpoint = el("agentEndpoint").value.trim();
    }
    if (create) {
      body.name = el("agentName").value.trim();
      body.model = el("agentModel").value.trim();
      body.key = el("agentKey").value.trim();
      el("agentKey").value = "";
    }
    busy = true;
    refreshControls();
    status.textContent = create ? "Creating agent…" : (operation === "start" ? "Starting " : "Stopping ") + worker + "…";
    try {
      await post("/api/agent", body);
      if (el("agents").hidden) return;
      status.textContent = create ? "Created " + body.name + ". Open Daily workspace → Agents to configure it." :
        worker + (operation === "start" ? " is online. Create an agent below." : " stopped.");
      if (create) el("agentName").value = "";
    } catch (err) {
      if (!el("agents").hidden) status.textContent = err.message;
      return;
    } finally { busy = false; refreshControls(); }
    action("status");
  }
  el("agentForm").onsubmit = e => { e.preventDefault(); manageAgent("create"); };
  el("startRouter").onclick = () => manageAgent("start");
  el("stopRouter").onclick = () => manageAgent("stop");
  el("notice").textContent = !secure ? "Sign-in, API keys and remote power controls require HTTPS." :
    remote ? "Unlock to manage VM power, providers, agents and updates. Installing an update requires approval at the Windows PC." :
    "Unlock to manage provider sign-in, API agents and VM power.";
  refreshControls();
  function table(title, columns, rows) {
    const h = document.createElement("h2");
    h.textContent = title;
    const t = document.createElement("table");
    const head = t.createTHead().insertRow();
    for (const label of columns) {
      const th = document.createElement("th");
      th.scope = "col";
      th.textContent = label;
      head.append(th);
    }
    const body = t.createTBody();
    for (const row of rows) {
      const tr = body.insertRow();
      for (const item of row) tr.insertCell().textContent = item;
    }
    el("details").append(h, t);
  }
  function status(s) {
    el("summary").textContent = "VM: " + s.vm + " · VM startup at Windows boot: " + s.boot + " · Last host check: " + new Date(s.checked).toLocaleString();
    el("details").replaceChildren();
    if (s.guest) {
      table("Agents", ["Workspace", "Agent", "Runtime", "Status"], (s.guest.agents || []).map(a => [a.workspace, a.name, a.runtime, a.status]));
      const when = value => value ? new Date(value).toLocaleString() : "—";
      table("Worker runtimes", ["Workspace", "Provider", "Connection", "Last success", "Last access failure"], s.guest.workers.map(w =>
        [w.workspace, w.name || w.provider, w.status, when(w.lastSuccess), when(w.lastAuthFailure)]));
      el("details").append("Recent history covers the last 10 runs per agent. Online means the worker is connected. A successful run confirms model access at that time.");
      table("Containers", ["Container", "Image", "Status"], s.guest.containers.map(c => [c.name, c.image, c.status]));
      if (s.guest.services?.length) {
        table("Ubuntu services", ["Unit", "State", "Substate", "Startup"], s.guest.services.map(u => [u.unit, u.state, u.substate, u.startup]));
      }
      if (s.guest.errors.length) el("details").append(s.guest.errors.join(" "));
    } else if (s.detail) el("details").append(s.detail);
    const boot = el("boot");
    boot.hidden = !["enabled","disabled"].includes(s.boot);
    boot.dataset.action = s.boot === "enabled" ? "boot-off" : "boot-on";
    boot.textContent = s.boot === "enabled" ? "Disable VM startup at boot" : "Enable VM startup at boot";
  }
  async function request(path, options = {}) {
    const response = await fetch(path, {...options, headers:{...headers, ...options.headers}});
    if (response.status === 401 && path !== "/api/lock") lock();
    if (!response.ok) throw Error((await response.text()).trim());
    return response;
  }
  async function action(a) {
    if (busy) return;
    busy = true;
    refreshControls();
    try {
      const job = async () => (await request("/api/job")).json();
      let j = await job();
      el("controls").hidden = false;
      if (!j.running) {
        await request("/api/action", {method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify({action:a})});
      }
      do {
        j = await job();
        if (j.running) {
          const progress = {
            status: "Checking VM status",
            check: "Checking for updates",
            start: "Starting the VM",
            stop: "Shutting down the VM",
            restart: "Restarting the VM",
            install: "Updating Multica",
            "boot-on": "Enabling VM startup at boot",
            "boot-off": "Disabling VM startup at boot"
          };
          el("summary").textContent = j.progress || (progress[j.action] || "Working") + "…";
          await new Promise(resolve => setTimeout(resolve, 1000));
        }
      } while (j.running);
      if (j.ok && j.action === "status") status(JSON.parse(j.message));
      else {
        el("result").textContent = j.message;
        el("summary").textContent = j.ok ? "Operation completed." : "Operation failed.";
        if (j.action !== "status") setTimeout(() => action("status"), 300);
      }
    } catch (error) {
      el("summary").textContent = error.message;
      if (keyRequired && el("controls").hidden) el("result").textContent = "On Windows run ./hyperv/Connect-Guest.ps1 -Action Manage from the installer checkout.";
    } finally { busy = false; refreshControls(); }
  }
  protectedButtons.forEach(b => b.onclick = () => {
    const a = b.dataset.action;
    if (a === "install" && !confirm("Install the update? Someone must approve it on the Windows PC. Both dashboards will briefly go offline.")) return;
    if (["stop","restart"].includes(a) && !confirm(b.textContent + "? Both dashboards may be unavailable until the VM and services are running again.")) return;
    action(a);
  });
  action("status");
  setInterval(() => {
    if (!document.hidden && !el("controls").hidden && !el("agents").contains(document.activeElement)) action("status");
  }, 60000);
}
