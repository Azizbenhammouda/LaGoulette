FROM maven:3.9-eclipse-temurin-21 AS build

WORKDIR /workspace
COPY pom.xml .
RUN mvn -B -q dependency:go-offline
COPY src ./src
RUN mvn -B -q package -DskipTests

FROM eclipse-temurin:21-jre-alpine
WORKDIR /app
RUN apk add --no-cache wget
COPY --from=build /workspace/target/douane-soap-0.1.0-SNAPSHOT.jar /app/douane-soap.jar

EXPOSE 9003
ENTRYPOINT ["java", "-XX:MaxRAMPercentage=75.0", "-jar", "/app/douane-soap.jar"]
