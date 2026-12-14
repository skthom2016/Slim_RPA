namespace Tracto.Designer.Unit.Tests.Validation;

using FluentAssertions;
using Tracto.Designer.Core.Scripting;
using Tracto.Designer.Core.Validation;
using Tracto.Designer.Infrastructure.Serialization;

public class SegmentWhenTests
{
    private const string Json = """
        { "id": "role", "name": "Role", "version": "1.0.0",
          "segments": [
            { "name": "Manager", "runtime": "desktop",
              "when": { "left": "${param.role.value}", "op": "equals", "right": "Manager", "ignoreCase": "true" },
              "steps": [ { "stepNumber": 1, "description": "d", "action": "delay", "parameters": { "ms": "100" } } ] } ] }
        """;

    [Fact]
    public void When_survives_a_load_and_save()
    {
        var ser = new JsonScriptSerializer();
        var script = ser.Deserialize(Json);
        script.Segments[0].When.Should().ContainKey("op").WhoseValue.Should().Be("equals");
        var again = ser.Deserialize(ser.Serialize(script));
        again.Segments[0].When.Should().BeEquivalentTo(script.Segments[0].When);
    }

    [Fact]
    public void A_valid_when_passes()
        => new ScriptValidator().Validate(new JsonScriptSerializer().Deserialize(Json)).IsValid.Should().BeTrue();

    [Theory]
    [InlineData("op", "is")]
    [InlineData("left", "")]
    [InlineData("right", "")]
    [InlineData("ignoreCase", "yes")]
    [InlineData("left", "${role.value}")]
    public void A_bad_when_is_an_error(string field, string value)
    {
        var script = new JsonScriptSerializer().Deserialize(Json);
        script.Segments[0].When![field] = value;
        new ScriptValidator().Validate(script).Errors.Should().Contain(e => e.RuleId == "VAL-050");
    }
}
