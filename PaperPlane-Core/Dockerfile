FROM maven:3.9.5-eclipse-temurin-17 AS build
WORKDIR /build
COPY pom.xml ./
RUN mvn -B -ntp dependency:go-offline
COPY src ./src
RUN mvn -B -ntp verify

FROM eclipse-temurin:17-jre-alpine
ARG COMMIT_SHA
LABEL org.opencontainers.image.revision=${COMMIT_SHA}
WORKDIR /paperplane
COPY --from=build /build/target/PaperPlane-Core-1.0.0.jar app.jar
EXPOSE 8080
ENTRYPOINT ["java", "-jar", "app.jar"]
