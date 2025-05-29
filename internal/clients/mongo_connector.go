package clients

import (
	"context"
	"log"
	"os"
	"sync"

	"github.com/Simone-Convertini/wild-arbitrage/internal/constants"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
	"go.mongodb.org/mongo-driver/mongo/readpref"
)

type MongoClient struct {
	uri      string
	database string
}

var clientMongo *mongo.Client
var muMongo sync.Mutex

func NewMongoClient() *MongoClient {
	uri := os.Getenv("MONGO_URI")
	database := constants.Database

	return &MongoClient{
		uri:      uri,
		database: database,
	}
}

// Go routines safe mongo.Client Singleton
func getMongoClient(mongoCli *MongoClient) *mongo.Client {
	if clientMongo == nil {
		muMongo.Lock()
		defer muMongo.Unlock()

		if clientMongo == nil {
			ctx := context.Background()

			client, err := mongo.Connect(
				ctx,
				options.Client().ApplyURI(mongoCli.uri),
			)
			if err != nil {
				if err = client.Ping(ctx, readpref.Primary()); err != nil {
					log.Fatal(err)
				}
			}

			return client
		} else {
			return clientMongo
		}

	} else {
		return clientMongo
	}
}

// Get collection from name
func (mc *MongoClient) GetCollection(name string) *mongo.Collection {
	db := getMongoClient(mc).Database(mc.database)
	return db.Collection(name)
}

// Transaction Handling funcitons
func (mc *MongoClient) StartTransaction(ctx context.Context) (mongo.Session, error) {
	session, err := getMongoClient(mc).StartSession()
	if err != nil {
		return nil, err
	}

	err = session.StartTransaction()
	if err != nil {
		session.EndSession(ctx)
		return nil, err
	}

	return session, nil
}

func (mc *MongoClient) CommitTransaction(ctx context.Context, session mongo.Session) error {
	err := session.CommitTransaction(ctx)
	if err != nil {
		session.AbortTransaction(ctx)
		session.EndSession(ctx)
		return err
	}

	session.EndSession(ctx)
	return nil
}
