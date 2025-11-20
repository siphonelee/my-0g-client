package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strings"

	"github.com/0gfoundation/0g-storage-client/common"
	zg_common "github.com/0gfoundation/0g-storage-client/common"
	"github.com/0gfoundation/0g-storage-client/common/blockchain"
	"github.com/0gfoundation/0g-storage-client/core"
	"github.com/0gfoundation/0g-storage-client/indexer"
	"github.com/0gfoundation/0g-storage-client/transfer"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/openweb3/web3go"
	"github.com/pkg/errors"
	"github.com/sirupsen/logrus"
	"github.com/urfave/cli/v2"
)

const FragmentSize = 4 * 1024 * 1024
const IndexerUrl = "https://indexer-storage-testnet-turbo.0g.ai"

func newUploader(ctx context.Context, segNum uint64, w3client *web3go.Client, opt transfer.UploadOption) (*transfer.Uploader, func(), error) {
	indexerClient, err := indexer.NewClient(IndexerUrl, indexer.IndexerClientOption{
		LogOption: zg_common.LogOption{Logger: logrus.StandardLogger()},
	})
	if err != nil {
		return nil, nil, errors.WithMessage(err, "failed to initialize indexer client")
	}

	up, err := indexerClient.NewUploaderFromIndexerNodes(ctx, segNum, w3client, opt.ExpectedReplica, nil, opt.Method, opt.FullTrusted)
	if err != nil {
		return nil, nil, err
	}

	return up, indexerClient.Close, nil
}

func uploadFileTo0gStorage(path, key *string) {
	w3client := blockchain.MustNewWeb3("https://evmrpc-testnet.0g.ai", *key)
	defer w3client.Close()

	opt := transfer.UploadOption{
		Tags:             hexutil.MustDecode("0x1234567890abcdef"),
		FinalityRequired: transfer.FileFinalized,
		TaskSize:         10, // Number of segments to upload in single rpc request
		ExpectedReplica:  1,  // expected number of replications to upload
		SkipTx:           false,
		Fee:              nil,
		Nonce:            nil,
		MaxGasPrice:      nil,
		NRetries:         0,     // number of retries for uploading when it's not gas price issue
		Step:             15,    // step of gas price increasing, step / 10 (for 15, the new gas price is 1.5 * last gas price)
		Method:           "min", // method for selecting nodes, can be max, min, random, or positive number, if provided a number, will fail if the requirement cannot be met
		FullTrusted:      true,  // whether to use full trusted nodes
	}

	file, err := core.Open(*path)
	if err != nil {
		logrus.WithError(err).Fatal("Failed to open file")
	}
	defer file.Close()

	ctx := context.Background()
	uploader, closer, err := newUploader(ctx, 1, w3client, opt)
	if err != nil {
		logrus.WithError(err).Fatal("Failed to initialize uploader")
	}
	defer closer()
	uploader.WithRoutines(runtime.GOMAXPROCS(0))

	_, roots, err := uploader.SplitableUpload(ctx, file, FragmentSize, opt)
	if err != nil && opt.FullTrusted {
		logrus.WithError(err).Fatal("Failed to upload file with full trusted nodes")
	}

	if err != nil {
		logrus.WithError(err).Fatal("Failed to upload file with full trusted nodes")
	}

	if len(roots) == 1 {
		logrus.Infof("file uploaded, root = %v", roots[0])
	} else {
		s := make([]string, len(roots))
		for i, root := range roots {
			s[i] = root.String()
		}
		logrus.Infof("file uploaded in %v fragments, roots = %v", len(roots), strings.Join(s, ","))
	}
}

func newDownloader() (transfer.IDownloader, func(), error) {
	indexerClient, err := indexer.NewClient(IndexerUrl, indexer.IndexerClientOption{
		FullTrusted: false,
		LogOption:   common.LogOption{Logger: logrus.StandardLogger()},
	})
	if err != nil {
		return nil, nil, errors.WithMessage(err, "failed to initialize indexer client")
	}

	return indexerClient, indexerClient.Close, nil
}

func downloadFileFrom0gStorage(root, toFile *string) {
	downloader, closer, err := newDownloader()
	if err != nil {
		logrus.WithError(err).Fatal("Failed to initialize downloader")
	}
	defer closer()

	if err := downloader.Download(context.Background(), *root, *toFile, false); err != nil {
		logrus.WithError(err).Fatal("Failed to download file")
	}
}

func main() {
	app := &cli.App{
		Name:  "my-0g-client",
		Usage: "A client for 0g storage with upload and download commands",
		Commands: []*cli.Command{
			{
				Name:  "upload",
				Usage: "Upload a file to 0g storage",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:     "file",
						Aliases:  []string{"f"},
						Usage:    "Path to the file to upload",
						Required: true,
					},
					&cli.StringFlag{
						Name:     "key",
						Aliases:  []string{"k"},
						Usage:    "Private key to interact with smart contract",
						Required: true,
					},
				},
				Action: func(c *cli.Context) error {
					filePath := c.String("file")
					key := c.String("key")
					fmt.Printf("Uploading file: %s\n", filePath)
					// TODO: Add upload logic here
					uploadFileTo0gStorage(&filePath, &key)
					return nil
				},
			},
			{
				Name:  "download",
				Usage: "Download a file from 0g storage",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:     "root",
						Aliases:  []string{"r"},
						Usage:    "root of the file to download",
						Required: true,
					},
					&cli.StringFlag{
						Name:    "output",
						Aliases: []string{"o"},
						Usage:   "Path to save the downloaded file",
					},
				},
				Action: func(c *cli.Context) error {
					root := c.String("root")
					outputPath := c.String("output")
					fmt.Printf("Downloading file with root hash: %s to %s\n", root, outputPath)
					// TODO: Add download logic here
					downloadFileFrom0gStorage(&root, &outputPath)
					return nil
				},
			},
		},
	}

	err := app.Run(os.Args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
