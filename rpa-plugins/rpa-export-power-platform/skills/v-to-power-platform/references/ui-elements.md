# Writing UI elements: `flows/<key>.elements.json`

Created: 2026-12-31 | Last updated: 2026-12-31

A browser or window action of a desktop flow names its element as `appmask['screen']['element']`. The elements stand in this file. It is needed only
when the script has such names. In `solution.json` the flow names it: `"elements": "flows/<key>.elements.json"`. `build-solution.js` puts it into the solution and adds the `saveId`.

**Mark:** the format was read in public flows copied from the designer. A file with elements written by hand was **not run**: whether an import takes
it is open. Try it first with one screen, one element and one harmless action (read a text), before writing all elements. When it does not work, let the
developer capture the elements (see [Capture](#when-the-developer-captures)).

## Choose the way

| Situation | Way |
|---|---|
| The action works by title and class (`...ByTitleClass`), keys, a file or a command line | No element. Prefer this for opening, focusing, waiting for and closing windows |
| A page or window can be reached through an API, a file or a connector | No screen at all |
| Web page, V has an id, name, class path or a fixed text | Write a custom selector by hand |
| Window, V has the process and a name or automation id | Write the attributes by hand |
| V has only a picture, a position, or a description in words | The developer captures the element |
| Canvas, Citrix, remote desktop | No elements: pictures, OCR or keys; the developer sets them up |

## Shape

```json
{
  "Screens": [
    {
      "Controls": [
        {
          "AutomationProtocol": null,
          "ScreenShot": null,
          "ElementTypeName": "Button",
          "InstanceId": "7d5f0c1e-4a44-4a0f-9a53-0d7c1f0b1a01",
          "Name": "Button Save",
          "SelectorCount": 1,
          "Selectors": [
            {
              "CustomSelector": "form[Id=\"order\"] button[Name=\"save\"]",
              "Elements": [],
              "Ignore": false,
              "ImageSelector": null,
              "IsCustom": true,
              "IsImageBased": false,
              "IsPlaceholderSelector": false,
              "IsWindowsInstance": false,
              "Name": "Default Selector",
              "Properties": []
            }
          ],
          "Tag": "button",
          "ScreenshotPath": null
        }
      ],
      "Handle": { "value": 0 },
      "ProcessName": null,
      "ScreenShot": null,
      "ElementTypeName": "Web Page",
      "InstanceId": "7d5f0c1e-4a44-4a0f-9a53-0d7c1f0b1a02",
      "Name": "Web page Orders",
      "SelectorCount": 1,
      "Selectors": [
        {
          "CustomSelector": null,
          "Elements": [
            { "Attributes": [], "CustomValue": "domcontainer", "Ignore": false, "Name": "Web page Orders", "Tag": "domcontainer" }
          ],
          "Ignore": false,
          "ImageSelector": null,
          "IsCustom": false,
          "IsImageBased": false,
          "IsPlaceholderSelector": false,
          "IsWindowsInstance": false,
          "Name": "Default Selector",
          "Properties": []
        }
      ],
      "Tag": "domcontainer",
      "ScreenshotPath": null
    }
  ],
  "Version": 1
}
```

In the script: `Control: appmask['Web page Orders']['Button Save']`.

| Field | Value |
|---|---|
| `Screens` | One entry per window or web page. All elements of a page stand below it |
| `Name` | Free, unique in its list. The script must have exactly the same text. **Leave out apostrophes**; when captured names have them, the script writes `\'` |
| `InstanceId` | A new id for each screen and element: `node -e "console.log(crypto.randomUUID())"`. Never changed later |
| `Selectors` | Several are tried in order. `SelectorCount` is their number |
| `AutomationProtocol` | Web: `null` or `uia3` were seen. Window: `uia3`, or `uia2` when the element was captured that way |
| `ScreenShot`, `ScreenshotPath` | `null`: only pictures for the designer. Never put a picture with data of people in |
| `ElementTypeName`, `Tag` | From the tables below |

The web screen is always the same: only `Name` (twice) and `InstanceId` change. It does not hold the address; the browser instance in the action decides
which page is meant.

## Web elements

Use `CustomSelector` with `IsCustom: true` and an empty `Elements`. It is the text a developer sees in the text editor of the selector
([custom selectors](https://learn.microsoft.com/en-us/power-automate/desktop-flows/build-custom-selectors)).

| Piece | Example |
|---|---|
| Tag and attribute | `input[Id="number"]`, `input[Name="qty"]`, `a[Href="/orders"]` |
| Part of a value | `div[Class*="total"]` |
| Text of the element | `button:Contains("Save")` |
| Position, from 0 | `table[Id="items"] > tbody > tr:eq(2) > td:eq(1)` |
| Child, any level below | `form > input`, `form input` |
| Frame | `iframe[Src="/content"] input[Id="number"]` |
| Variable of the flow | `tr:eq(%Index%) > td:eq(1)`, `input[Name="qty-%Index%"]` |

- Names of attributes start with a capital letter: `Id`, `Name`, `Class`, `Title`, `Type`, `Value`, `Src`, `Href`.
- In JSON every `"` in the selector is written `\"`.
- Take the shortest selector that finds one element: id first, then name, then a fixed text, a path with positions last. Ids that look generated (`ember123`,
  `ctl00_x_17`) change.
- The text in `:Contains()` depends on the language of the page.

| Element | `ElementTypeName` | `Tag` |
|---|---|---|
| Button | `Button` | `button` |
| Text field | `Input text` | `input` |
| Password field | `Input text` (check the name) | `input` |
| Button made with `input` | `Input submit` | `input` |
| Checkbox | `Input checkbox` | `input` |
| Long text field | `Text area` | `textarea` |
| Drop-down list | `Select` | `select` |
| Link | `Anchor` | `a` |
| Text, area | `Span`, `Div` | `span`, `div` |
| Cell of a table | `Table data cell` | `td` |

## Windows and their elements

Here the selector is a list of `Elements` from outside to inside, each with attributes. `Ignore: false` means the attribute is used. A screen:

```json
{
  "Controls": [
    {
      "AutomationProtocol": "uia3",
      "ScreenShot": null,
      "ElementTypeName": "Edit",
      "InstanceId": "7d5f0c1e-4a44-4a0f-9a53-0d7c1f0b1a03",
      "Name": "Edit Number",
      "SelectorCount": 1,
      "Selectors": [
        {
          "CustomSelector": null,
          "Elements": [
            {
              "Attributes": [
                { "Ignore": false, "IsOrdinal": false, "Name": "Id", "Operation": "EqualTo", "Value": "txtNumber" },
                { "Ignore": true, "IsOrdinal": false, "Name": "Name", "Operation": "EqualTo", "Value": "Number" },
                { "Ignore": true, "IsOrdinal": true, "Name": "Ordinal", "Operation": "EqualTo", "Value": 0 }
              ],
              "CustomValue": null,
              "Ignore": false,
              "Name": "Edit Number",
              "Tag": "edit"
            }
          ],
          "Ignore": false,
          "ImageSelector": null,
          "IsCustom": false,
          "IsImageBased": false,
          "IsPlaceholderSelector": false,
          "IsWindowsInstance": false,
          "Name": "Default Selector",
          "Properties": []
        }
      ],
      "Tag": "edit",
      "ScreenshotPath": null
    }
  ],
  "Handle": { "value": 0 },
  "ProcessName": null,
  "ScreenShot": null,
  "ElementTypeName": "Window",
  "InstanceId": "7d5f0c1e-4a44-4a0f-9a53-0d7c1f0b1a04",
  "Name": "Window Orders",
  "SelectorCount": 1,
  "Selectors": [
    {
      "CustomSelector": null,
      "Elements": [
        {
          "Attributes": [
            { "Ignore": false, "IsOrdinal": false, "Name": "Name", "Operation": "Contains", "Value": "Orders" },
            { "Ignore": false, "IsOrdinal": false, "Name": "Process", "Operation": "EqualTo", "Value": "orders" }
          ],
          "CustomValue": null,
          "Ignore": false,
          "Name": "Window Orders",
          "Tag": "window"
        }
      ],
      "Ignore": false,
      "ImageSelector": null,
      "IsCustom": false,
      "IsImageBased": false,
      "IsPlaceholderSelector": false,
      "IsWindowsInstance": false,
      "Name": "Default Selector",
      "Properties": []
    }
  ],
  "Tag": "window",
  "ScreenshotPath": null
}
```

- `Process` is the program name without `.exe`. `Name` of a window is its title; use `Contains` when the title holds a file name or number.
- `Id` is the automation id, `Class` the class name. Attributes seen: `Class`, `Enabled`, `Id`, `Name`, `Ordinal`, `Process`, `Visible`, `IsDefault`,
  `Selected`, `Expanded`, `Checked`, `Password`. `Operation` seen: `EqualTo`, `Contains`.
- `Ordinal` is a number from 0 and has `IsOrdinal: true`; the values of `Enabled` and `Visible` are `true` or `false`.
- Give the element itself; add a parent (`pane`, `document`, `group`, `titlebar`) only when the element alone is not unique.
- Tags: `button`, `edit`, `combobox`, `checkbox`, `radiobutton`, `text`, `menuitem`, `tabitem`, `listitem`, `treeitem`, `tree`, `image`, `pane`,
  `document`, `group`, `toolbar`, `window`. `ElementTypeName` is the same in words: `Combo Box`, `Check Box`, `Radio Button`, `Menu Item`, `List Item`.

## From V

`impl.target` and the entry of `applications` give the parts. The selector of the source tool is read, never copied: each tool has its own language.

| V | Element file |
|---|---|
| `applications.kind` web, or window | The kind of screen |
| `applications.title` | `Name` of the window attribute, with `Contains` when it changes |
| `applications.path` | `Process`: the file name without `.exe` |
| `target.attributes.id`, `.name`, `.class` | `Id`, `Name`, `Class` |
| `target.attributes.css` | Rewrite: `#a` is `[Id="a"]`, `.b` is `[Class*="b"]`, `[name=x]` is `[Name="x"]` |
| UiPath `aaname`, `innertext` | `Name` for a window, `:Contains("...")` for a page |
| UiPath `id`, `automationid`; `cls`; `app` | `Id`; `Class`; `Process` |
| UiPath `idx` (from 1) | `Ordinal`, `:eq()` (from 0): one less, and only as last resort |
| `*` in a value | `Contains`, `*=` |
| A variable in a value | `%Variable%` in a custom selector |
| `target.role`, `target.label` | `Tag`, `ElementTypeName`, `Name` in this file |
| `target.keys` | The second way: a send keys action after the window has the focus |

An attribute that V does not have is not invented. List the elements that were written without having been seen in the application in the report, as to be checked.

## When the developer captures

Capture is right when V has no usable attribute, when a hand-written element is not found, or when the import refuses the file.

1. The developer opens the desktop flow in the designer, opens **UI elements**, chooses **Add UI element**, and presses Ctrl and clicks on each element
   in your list ([UI elements](https://learn.microsoft.com/en-us/power-automate/desktop-flows/ui-elements)). Give the list with the exact names from the script.
2. The developer renames screens and elements to these names, saves, and writes "continue".
3. Fetch the flow into a **new** folder and take the file `ControlRepository_*.json` of this flow. Its content without `saveId` is
   `flows/<key>.elements.json`. Then build again.

**A push replaces the elements of the flow with those of this file.** After a capture take them over before the next push; otherwise they are lost.
Before keeping the file, look for texts of people, customers or amounts in names and values, and set the pictures to `null`.

Quicker for one element: the developer copies one action that uses it in the designer and pastes it into a text file. Below
`# [ControlRepository][PowerAutomateDesktop]` stands the element: `Repository` is a JSON text with the same `Screens`.

## Before building

- Every `appmask['screen']['element']` of the script is in the file, with the same names, and nothing else is.
- All ids are different; `SelectorCount` is right; the file is valid JSON.
- No selector holds a value of one test case, such as a number of an order.
