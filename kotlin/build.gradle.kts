// The Kotlin frontend of shallowlint: reads the Kotlin sources of Gradle projects with the K2 compiler's frontend
// (FIR, resolution only) and prints their model as JSON. Built as one jar with its dependencies inside.
import groovy.json.JsonSlurper
import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    kotlin("jvm") version "2.4.21"
    id("com.gradleup.shadow") version "9.6.1"
}

// The compiler whose FIR the frontend reads. FIR is an internal API: every upgrade needs a compile and a golden run.
val kotlinCompiler = "2.4.21"

group = "dev.shallowlint"
// Kept in step with shallowlint: the version is the one in the repository's package.json.
version = (JsonSlurper().parse(rootDir.resolve("../package.json")) as Map<*, *>)["version"] as String

repositories {
    mavenCentral()
}

dependencies {
    implementation("org.jetbrains.kotlin:kotlin-compiler-embeddable:$kotlinCompiler")
    testImplementation(kotlin("test"))
}

java {
    sourceCompatibility = JavaVersion.VERSION_17
    targetCompatibility = JavaVersion.VERSION_17
}

kotlin {
    compilerOptions {
        jvmTarget.set(JvmTarget.JVM_17)
        optIn.addAll(
            "org.jetbrains.kotlin.fir.symbols.SymbolInternals",
            "org.jetbrains.kotlin.fir.declarations.DirectDeclarationsAccess",
        )
    }
}

tasks.processResources {
    val properties = mapOf("version" to project.version, "compiler" to kotlinCompiler)
    inputs.properties(properties)
    filesMatching("shallowlint-kotlin.properties") { expand(properties) }
}

tasks.jar {
    manifest { attributes("Main-Class" to "shallowlint.kotlin.MainKt") }
}

tasks.shadowJar {
    archiveFileName.set("shallowlint-kotlin.jar")
    manifest { attributes("Main-Class" to "shallowlint.kotlin.MainKt") }
    mergeServiceFiles()
    exclude("META-INF/*.SF", "META-INF/*.DSA", "META-INF/*.RSA", "META-INF/versions/9/module-info.class")
}

tasks.test {
    useJUnitPlatform()
    systemProperty("shallowlint.fixtures", rootDir.resolve("../test/fixtures/kotlin").absolutePath)
    systemProperty("shallowlint.update", System.getProperty("shallowlint.update") ?: "")
    maxHeapSize = "2g"
}

tasks.assemble {
    dependsOn(tasks.shadowJar)
}
