An organization's servers for the infra workspace: this machine, an existing SSH config, an Ásbrú import, or hosts added one by one.

1. Which organization (AskUserQuestion with the organizations, unless known). `setup_status` says whether it has a servers file and how many hosts.

2. Ask where its servers are: "Only this machine" / "An SSH config file I have" / "Ásbrú Connection Manager" / "I'll add them one by one".
   - Only this machine: nothing to do; every organization has the host local (a shell here, for the cloud CLIs).
     Docs: servers/servers-file#this-machine
   - An SSH config: ask its path (relative to the organization's folder, or ~/…). `config_set(org, "servers.file", "infra/ssh_config")`. Its `#@` lines group and describe the hosts.
     Docs: servers/servers-file#where-it-is
   - Ásbrú: tell them to close Ásbrú first, then Settings → the organization → Servers → Import from Ásbrú, and pick its groups; or in a shell `desk servers import-asbru -org <Org's folder>`.
     Docs: servers/asbru
   - One by one: in the organization's Servers view, the server picker's last row, New server; or make a card and ask its Claude to add them (its add_server tool, which the user approves).
     Docs: servers/overview#adding-and-editing-a-server

3. Optional: what every infra Claude of the organization should know (free answer: how its servers are run, what never to touch). `config_set(org, "servers.instructions", "…")`.

4. Check: `setup_status` shows the file and its hosts (a hand edit is read again a few seconds after it is saved; Reload next to Organizations in the sidebar reads it now).
   Docs: servers/overview
