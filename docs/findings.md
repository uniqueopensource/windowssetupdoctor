# Finding reference

Find the code from your report below. Each example describes one possible cause. Start with the process that produced the report, since an editor and a terminal can inherit different environments. Review redacted reports before sharing them.

## Windows and PATH

| Code | Meaning | Example | Next step |
| --- | --- | --- | --- |
| `WINDOWS_ONLY` | Windows checks are unavailable on this system. | A scan ran in a Linux shell. | Repeat the scan in the Windows terminal where you see the problem. |
| `PATH_STALE_PROCESS` | A folder in the saved system or user PATH is missing from the process PATH. | An installer updated PATH while the terminal was open. | Open a new terminal and scan again. For an integrated terminal, restart the editor first. |
| `PATH_SKIPPED` | Some entries could not be searched safely. | A relative folder or an unexpanded `%JAVA_HOME%` appears in PATH. | Check the counts by reason and verify that the expected folders resolve to absolute local paths. |
| `PATH_LIMIT` | The scanner reached its entry limit. | Repeated tool directories push a needed folder beyond the first 512 entries. | Inspect the process PATH for duplicates and compare it with a fresh terminal. |
| `PATH_MISSING_FOLDERS` | A listed directory no longer exists. | PATH still includes a directory for an older SDK. | Check whether the SDK moved before changing PATH. |

## Tool versions

| Code | Meaning | Example | Next step |
| --- | --- | --- | --- |
| `TOOL_VERSIONS_MISMATCH` | Python or Node on PATH matches none of the versions in `.tool-versions`. | The project lists `nodejs 18 20` but PATH selects 22. | Select a listed version and rescan in a fresh terminal. |
| `TOOL_VERSIONS_UNVERIFIED` | A selector or installed version could not be compared. | The Python line includes `system`. | Check which version the project manager selects for that entry. |

## Python

| Code | Meaning | Example | Next step |
| --- | --- | --- | --- |
| `PYTHON_LAUNCHER` | The Python launcher is available. | `py.exe` and `python.exe` select different installations. | Confirm which interpreter the project expects and which launcher your command uses. |
| `PYTHON_SHIM` | PATH and PATHEXT select a Python command shim. | A pyenv-win folder contains `python.bat` before an installed `python.exe`. | Check the version manager's selection for this folder. The scanner does not run the shim. |
| `PYTHON_REQUIRES_MISMATCH` | Python on PATH does not satisfy the project’s `requires-python` in `pyproject.toml`. | The project requires `>=3.13` but PATH selects 3.12.10. | Select a compatible Python environment and rescan. |
| `PYTHON_REQUIRES_UNVERIFIED` | The scanner cannot compare the project requirement safely. | A specifier uses a pre-release, or file version evidence is unavailable. | Check the project’s requirement and interpreter selection. |
| `PYTHON_PIN_MISMATCH` | Python on PATH differs from the version requested by `.python-version`. | The project requests 3.8 but PATH selects 3.12.10. | Select the intended environment and scan again in a fresh terminal. |
| `PYTHON_PIN_UNVERIFIED` | The scanner cannot compare the project pin with a recognized Python release. | A pin uses `system` or the executable has no usable version information. | Resolve the pin with the project's version manager and check the interpreter selection. |
| `EDITOR_PYTHON_MISSING` | The selected editor interpreter cannot be found. | The selected virtual environment was moved. | Select an existing, trusted interpreter in the editor and open a fresh terminal. |
| `PYTHON_EDITOR_MISMATCH` | The editor and PATH resolve different Python executables. | The editor uses `.venv` while the shell finds a global installation. | Compare the paths and select the intended environment in both places. |
| `PYTHON_UV_PROJECT` | The workspace contains a regular `uv.lock` file. uv can use a managed interpreter outside PATH. | With no Python on PATH, `.python-version` requests 3.12 and `pyproject.toml` requires `>=3.11`. The scanner cannot confirm which interpreter uv selects. | Check the interpreter in the project environment. The scanner does not run uv or Python. |
| `PYTHON_NOT_FOUND` | No Python executable was found on PATH for a Python project without a detected uv lockfile. | Only the launcher is on PATH. | Check the intended interpreter location and activate the project environment. |
| `PYTHON_WINDOWS_APPS_ALIAS` | The first Python match is in WindowsApps. | An app execution alias precedes a local installation. | Review the alias and the order of the intended Python directories. |
| `PYTHON_MULTIPLE_PATHS` | PATH contains several Python candidates. | Python 3.11 and 3.12 are both installed. | Check the first match against the project requirement before changing any installation. |
| `PYTHON_ENV_PATH_MISMATCH` | The active environment and PATH disagree. | An activated environment still resolves Python outside its folder. | Reactivate the intended environment and scan from that same terminal. |
| `PYTHON_PROJECT_VENV_NOT_ACTIVE` | The project's virtual environment is not first on PATH. | A project has `.venv` but the terminal uses global Python. | Confirm the environment belongs to the project before activating it. |
| `PIP_PATH_MISMATCH` | The pip and Python paths suggest different installations. | Python is in a virtual environment and pip is global. | Use the intended trusted interpreter with `-m pip` and check its version. |

## Node.js

| Code | Meaning | Example | Next step |
| --- | --- | --- | --- |
| `NODE_NOT_FOUND` | No Node executable was found for this project. | A project has a Node pin but the shell has no Node installation on PATH. | Check the pin and select the intended installation in a new terminal. |
| `NODE_MULTIPLE_PATHS` | Several Node executables were found. | A version manager and a standalone installation both supply Node. | Confirm which directory comes first and which tool manages it. |
| `NODE_PINS_CONFLICT` | Project declarations are incompatible. | Volta pins Node 20 but the project requires Node 22 or later. | Compare the declarations with CI and agree on a supported version before editing them. |
| `NODE_VERSION_UNVERIFIED` | The scanner could not establish a stable Node version. | A launcher has no usable file version. | Verify the version of the trusted installation directly. |
| `NODE_RANGE_UNSUPPORTED` | The offline checker cannot interpret the declared range. | The range includes a prerelease qualifier. | Check the complete range with the project's package manager. |
| `NODE_ENGINE_MISMATCH` | The detected Node version is outside the engine range. | Node 20 is installed but the project requires at least 22. | Select a supported version and rescan in a fresh shell. |
| `NODE_LTS_ALIAS` | The scanner can explain this `.nvmrc` alias offline. | `lts/jod` refers to the Node 22 line; `lts/*` requests the latest long-term support release. | The dated table may be out of date. Named lines are compared by major only; use your version manager for an exact release. |
| `NODE_PIN_UNSUPPORTED` | The checker cannot resolve a pin to a stable version. | An `.nvmrc` file names an LTS line missing from the built-in table. | Resolve the alias with the project's trusted version manager. |
| `NODE_PIN_MISMATCH` | The detected version differs from a project pin. | The project pins 20.11.0 but PATH selects 22.14.0. | Check which pin the team uses and switch to the intended release. |

## Package managers and manifests

| Code | Meaning | Example | Next step |
| --- | --- | --- | --- |
| `PACKAGE_MANAGER_NOT_FOUND` | The declared package manager has no matching launcher on PATH. | The project declares pnpm but only npm is available. | Check the declared manager's installation and any Corepack shims in use. |
| `NPM_NOT_FOUND` | No npm launcher was found where one was expected. | Node is visible but its npm launcher is missing. | Confirm whether the project uses npm and inspect the selected installation. |
| `NPM_PATH_MISMATCH` | Node and npm were found in different folders. | One path comes from a version manager and the other from a previous installation. | Check whether the separate shim is intentional before changing PATH. |
| `NPM_VERSION_UNVERIFIED` | The scanner found npm but cannot verify its version without running it. | The project requires npm 10 and PATH contains an npm launcher. | Compare the version from a trusted npm installation with the declared range. |
| `NPM_ENGINE_INVALID` | The npm requirement is missing usable text. | The manifest sets `engines.npm` to a number. | Check that the intended range is a nonempty string. |
| `PACKAGE_JSON_INVALID` | The manifest could not be parsed as expected. | A trailing comma makes the JSON invalid. | Check the JSON syntax and ensure the Node requirement is a string. |
| `PACKAGE_JSON_SKIPPED` | The scanner could not inspect the manifest within its limits. | The file is larger than 1 MiB or resolves outside the workspace. | Verify the file location, size and readability without widening permissions. |
