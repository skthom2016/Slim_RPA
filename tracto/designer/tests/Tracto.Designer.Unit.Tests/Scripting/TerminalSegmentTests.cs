namespace Tracto.Designer.Unit.Tests.Scripting;

using System.Text.Json;
using FluentAssertions;
using Tracto.Designer.App.ViewModels;
using Tracto.Designer.Core.Scripting;
using Tracto.Designer.Core.Validation;
using Tracto.Designer.Infrastructure.Serialization;

/// <summary>Terminal segments in the Designer, alone and between desktop and browser segments.</summary>
public class TerminalSegmentTests
{
    private static ScriptStep Shell(int n, string command, string? storeAs = null, string? shell = null)
    {
        var step = new ScriptStep { StepNumber = n, Action = "shell.run", Description = "run" };
        step.Parameters["command"] = command;
        if (shell is not null) step.Parameters["shell"] = shell;
        if (storeAs is not null) step.Parameters["storeAs"] = storeAs;
        return step;
    }

    /// <summary>desktop, then terminal, then browser, then terminal; each passes a value on.</summary>
    private static Script FourSegments()
    {
        var s = new Script { Id = "mixed-flow", Name = "Mixed Flow", Version = "1.0.0" };
        s.Params["folder"] = @"C:\Reports";

        var desktop = new ScriptSegment { Name = "Read the note", Runtime = "desktop" };
        desktop.Steps.Add(new ScriptStep { StepNumber = 1, Action = "clipboard.get", Description = "Read clipboard",
            Parameters = { ["storeAs"] = "note" } });

        var terminal1 = new ScriptSegment { Name = "Count files", Runtime = "terminal" };
        terminal1.Steps.Add(Shell(1, "(Get-ChildItem '${param.folder}').Count", "count"));
        terminal1.Steps.Add(Shell(2, "echo ${param.note.firstLine}", "echoed", "cmd"));

        var browser = new ScriptSegment { Name = "Search", Runtime = "browser" };
        browser.Steps.Add(new ScriptStep { StepNumber = 1, Action = "navigate", Description = "Open",
            Parameters = { ["url"] = "https://www.bing.com/search?q=${param.count}" } });
        browser.Steps.Add(new ScriptStep { StepNumber = 2, Action = "getText", Description = "Title",
            Parameters = { ["css"] = "h1", ["storeAs"] = "title" } });

        var terminal2 = new ScriptSegment { Name = "Log it", Runtime = "terminal" };
        terminal2.Steps.Add(Shell(1, "Add-Content log.txt \"${param.title} ${env:GP100_LOG_TOKEN}\""));

        s.Segments.Add(desktop);
        s.Segments.Add(terminal1);
        s.Segments.Add(browser);
        s.Segments.Add(terminal2);
        return s;
    }

    [Fact]
    public void The_Catalog_Offers_Shell_Run_For_A_Terminal_Segment()
    {
        ActionCatalog.NamesFor("terminal").Where(a => !ActionCatalog.IsMarker(a)).Should().Equal("http.get", "http.post", "shell.run");
        ActionCatalog.NamesFor("browser").Should().Contain(["http.get", "http.post"]);
        ActionCatalog.Find("browser", "http.post")!.NeedsElement.Should().BeFalse();
        ActionCatalog.OutputsOf("terminal", "shell.run").Should()
            .Contain(["value", "exitCode", "stdout", "stderr", "firstLine", "lineCount"]);
        ActionCatalog.Find("terminal", "shell.run")!.AllParameters.Should()
            .Contain(["command", "shell", "workingDir", "okExitCodes", "timeoutMs", "commandRef", "args", "env"]);
    }

    [Fact]
    public void Desktop_Terminal_Browser_Terminal_Validates_Without_Errors()
    {
        var result = new ScriptValidator().Validate(FourSegments());

        result.Errors.Where(e => e.Severity == ValidationSeverity.Error).Should().BeEmpty();
        result.Errors.Should().NotContain(e => e.RuleId == "VAL-031", "shell.run is a known terminal action");
    }

    [Fact]
    public void Desktop_Terminal_Browser_Terminal_Round_Trips_Through_Json_In_Order()
    {
        var ser = new JsonScriptSerializer();
        var json = ser.Serialize(FourSegments());
        var back = ser.Deserialize(json);

        back.Segments.Select(g => g.Runtime).Should().Equal("desktop", "terminal", "browser", "terminal");
        back.Segments[1].Steps[1].Parameters["shell"].Should().Be("cmd");
        back.Segments[3].Steps[0].Parameters["command"].Should().Contain("${env:GP100_LOG_TOKEN}");

        using var doc = JsonDocument.Parse(json);
        doc.RootElement.TryGetProperty("targetRuntime", out _).Should().BeFalse();
        doc.RootElement.GetProperty("segments")[3].GetProperty("runtime").GetString().Should().Be("terminal");
    }

    [Fact]
    public void A_Terminal_Output_Is_Offered_To_Later_Segments()
    {
        var s = FourSegments();
        var vm = new ScriptEditorViewModel();
        vm.LoadScript(s);
        vm.SelectedSegment = s.Segments[1];
        vm.SelectedStep = s.Segments[1].Steps[1];
        vm.AvailableData.Select(d => d.Reference).Should().Contain("${count.exitCode}");

        vm.SelectedSegment = s.Segments[2];
        vm.SelectedStep = s.Segments[2].Steps[0];
        vm.AvailableData.Select(d => d.Reference).Should().Contain(["${param.count}", "${param.count.firstLine}"]);
    }

    [Fact]
    public void A_New_Step_In_A_Terminal_Segment_Starts_As_Shell_Run()
    {
        var vm = new ScriptEditorViewModel();
        vm.LoadScript(FourSegments());
        vm.SelectedSegment = vm.Script!.Segments[3];

        vm.AddStepCommand.Execute(null);

        var added = vm.Script.Segments[3].Steps[^1];
        added.Action.Should().Be("shell.run");
        added.Parameters.Should().ContainKey("command");
        added.StepNumber.Should().Be(2);
    }

    [Fact]
    public void A_Segment_Can_Be_Switched_To_Terminal_And_Back()
    {
        var vm = new ScriptEditorViewModel();
        vm.LoadScript(FourSegments());

        vm.RuntimeOptions.Should().Contain("terminal");
        vm.AddSegmentCommand.Execute(null);
        vm.SelectedSegment!.Runtime = "terminal";
        vm.ActionOptions.Where(a => !ActionCatalog.IsMarker(a)).Should().Equal("http.get", "http.post", "shell.run");
        vm.SelectedSegment.Runtime = "desktop";
        vm.ActionOptions.Should().Contain("app.launch");
    }

    [Theory]
    [InlineData(null, null, "VAL-041")]
    [InlineData("echo hi", "my-cmd", "VAL-041")]
    public void Shell_Run_Needs_Exactly_One_Of_Command_And_CommandRef(string? command, string? commandRef, string rule)
    {
        var step = new ScriptStep { StepNumber = 1, Action = "shell.run" };
        if (command is not null) step.Parameters["command"] = command;
        if (commandRef is not null) step.Parameters["commandRef"] = commandRef;

        StepRules.Check("terminal", step).Should().Contain(i => i.RuleId == rule && i.IsError);
    }

    [Fact]
    public void Shell_Run_Rejects_An_Unknown_Shell_Bad_Exit_Codes_And_A_Secret_In_The_Folder()
    {
        var step = Shell(1, "echo hi", shell: "bash");
        step.Parameters["okExitCodes"] = "0;1";
        step.Parameters["workingDir"] = "${secret:PW}";

        var issues = StepRules.Check("terminal", step);

        issues.Select(i => i.RuleId).Should().Contain(["VAL-042", "VAL-043", "VAL-044"]);
    }

    [Fact]
    public void A_Plain_Shell_Run_Step_Has_No_Issues()
    {
        var step = Shell(1, "docker ps", "containers", "powershell");
        step.Parameters["okExitCodes"] = "0,1";
        step.Parameters["timeoutMs"] = "60000";

        StepRules.Check("terminal", step).Should().BeEmpty();
    }
}
