// Copyright Epic Games, Inc. All Rights Reserved.

using UnrealBuildTool;

public class Tenebris : ModuleRules
{
	public Tenebris(ReadOnlyTargetRules Target) : base(Target)
	{
		PCHUsage = PCHUsageMode.UseExplicitOrSharedPCHs;

		PublicDependencyModuleNames.AddRange(new string[] {
			"Core",
			"CoreUObject",
			"Engine",
			"InputCore",
			"EnhancedInput",
			"AIModule",
			"StateTreeModule",
			"GameplayStateTreeModule",
			"UMG",
			"Slate"
		});

		PrivateDependencyModuleNames.AddRange(new string[] { });

		PublicIncludePaths.AddRange(new string[] {
			"Tenebris",
			"Tenebris/Variant_Platforming",
			"Tenebris/Variant_Platforming/Animation",
			"Tenebris/Variant_Combat",
			"Tenebris/Variant_Combat/AI",
			"Tenebris/Variant_Combat/Animation",
			"Tenebris/Variant_Combat/Gameplay",
			"Tenebris/Variant_Combat/Interfaces",
			"Tenebris/Variant_Combat/UI",
			"Tenebris/Variant_SideScrolling",
			"Tenebris/Variant_SideScrolling/AI",
			"Tenebris/Variant_SideScrolling/Gameplay",
			"Tenebris/Variant_SideScrolling/Interfaces",
			"Tenebris/Variant_SideScrolling/UI"
		});

		// Uncomment if you are using Slate UI
		// PrivateDependencyModuleNames.AddRange(new string[] { "Slate", "SlateCore" });

		// Uncomment if you are using online features
		// PrivateDependencyModuleNames.Add("OnlineSubsystem");

		// To include OnlineSubsystemSteam, add it to the plugins section in your uproject file with the Enabled attribute set to true
	}
}
